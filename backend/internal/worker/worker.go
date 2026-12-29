// Package worker runs one independent dispatcher and two prefetch-one consumers.
package worker

import (
	"context"
	"errors"
	"log"
	"net"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"rowcraft/internal/progress"
	"rowcraft/internal/studio"
)

type Worker struct {
	Store    *studio.Store
	Cache    *progress.Cache
	Engine   string
	Broker   string
	Queue    string
	MemoryMB int
}

func (w Worker) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for _, loop := range []func(context.Context, *amqp.Channel) error{w.dispatch, w.consume, w.consume} {
		wg.Go(func() {
			for ctx.Err() == nil {
				if w.session(ctx, loop) != nil && ctx.Err() == nil {
					log.Print("worker channel interrupted, reconnecting")
				}
				select {
				case <-ctx.Done():
					return
				case <-time.After(time.Second):
				}
			}
		})
	}
	wg.Wait()
}

func (w Worker) session(ctx context.Context, loop func(context.Context, *amqp.Channel) error) error {
	conn, err := amqp.DialConfig(w.Broker, amqp.Config{Heartbeat: 5 * time.Second, Dial: func(network, addr string) (net.Conn, error) {
		d := net.Dialer{Timeout: 3 * time.Second}
		return d.DialContext(ctx, network, addr)
	}})
	if err != nil {
		return err
	}
	defer conn.CloseDeadline(time.Now().Add(time.Second))
	stop := context.AfterFunc(ctx, func() { conn.CloseDeadline(time.Now().Add(time.Second)) })
	defer stop()
	ch, err := conn.Channel()
	if err != nil {
		return err
	}
	if _, err = ch.QueueDeclare(w.Queue+".dead", true, false, false, false, amqp.Table{"x-max-length": int32(256)}); err != nil {
		return err
	}
	_, err = ch.QueueDeclare(w.Queue, true, false, false, false, amqp.Table{
		"x-dead-letter-exchange": "", "x-dead-letter-routing-key": w.Queue + ".dead",
		"x-max-length": int32(1024), "x-overflow": "reject-publish",
	})
	if err != nil {
		return err
	}
	return loop(ctx, ch)
}

func (w Worker) dispatch(ctx context.Context, ch *amqp.Channel) error {
	if err := ch.Confirm(false); err != nil {
		return err
	}
	returns := ch.NotifyReturn(make(chan amqp.Return, 1))
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
		work, stop := context.WithTimeout(ctx, 4*time.Second)
		err := w.Store.Recover(work)
		for i := 0; i < 8 && err == nil; i++ {
			var d studio.Dispatch
			d, err = w.Store.Reserve(work)
			if err != nil || d.ID == "" {
				break
			}
			if err = publish(work, ch, returns, w.Queue, d.ID); err == nil {
				err = w.Store.Confirm(work, d)
			}
		}
		stop()
		if err != nil {
			return err
		}
	}
}

func publish(ctx context.Context, ch *amqp.Channel, returns <-chan amqp.Return, queue, id string) error {
	confirm, err := ch.PublishWithDeferredConfirmWithContext(ctx, "", queue, true, false, amqp.Publishing{
		DeliveryMode: amqp.Persistent, Type: "profile.v1", Body: []byte(id),
	})
	if err != nil {
		return err
	}
	if ok, err := confirm.WaitContext(ctx); err != nil || !ok {
		return errors.New("dispatch unconfirmed")
	}
	select {
	case <-returns:
		return errors.New("dispatch returned")
	default:
		return nil
	}
}

func (w Worker) consume(ctx context.Context, ch *amqp.Channel) error {
	if err := ch.Qos(1, 0, false); err != nil {
		return err
	}
	deliveries, err := ch.ConsumeWithContext(ctx, w.Queue, "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	for msg := range deliveries {
		if ctx.Err() != nil {
			return nil
		}
		if msg.Type != "profile.v1" || len(msg.Body) != 36 {
			if err = msg.Reject(false); err != nil {
				return err
			}
			continue
		}
		claim, stop := context.WithTimeout(ctx, 3*time.Second)
		lease, err := w.Store.Claim(claim, string(msg.Body))
		stop()
		if errors.Is(err, studio.ErrHidden) {
			if err = msg.Reject(false); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		dead := false
		if lease.ID != "" {
			dead, err = w.execute(ctx, lease)
			if err != nil {
				return err
			}
		}
		if dead {
			err = msg.Reject(false)
		} else {
			err = msg.Ack(false)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (w Worker) execute(ctx context.Context, l studio.Lease) (bool, error) {
	work, cancel := context.WithTimeout(ctx, 45*time.Second)
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-work.Done():
				return
			case <-tick.C:
			}
			beat, stop := context.WithTimeout(work, 2*time.Second)
			ok, err := w.Store.Renew(beat, l)
			stop()
			if err != nil || !ok {
				cancel()
				return
			}
		}
	}()
	report := func(n int) { w.Cache.Report(work, l.ID, l.Number, n) }
	report(5)
	source, err := w.Store.Source(work, l)
	var result *studio.Profile
	var output *studio.Output
	if err == nil && l.Plan != nil {
		var enter func(int) error
		if l.Pipeline {
			enter = func(index int) error { return w.Store.EnterNode(work, l, index) }
		}
		if l.Plan.Graph != nil {
			var secondary *studio.CSV
			secondary, err = w.Store.SecondarySource(work, l)
			if err == nil {
				output, err = l.Plan.Graph.ExecuteMulti(work, source, secondary, w.Engine, w.MemoryMB, report, enter)
			}
		} else {
			output, err = source.ExecutePlan(work, *l.Plan, w.Engine, w.MemoryMB, report, enter)
		}
	} else if err == nil {
		result, err = source.Analyze(work, w.Engine, w.MemoryMB, report)
	}
	outcome := "succeeded"
	var dataError *studio.CSVError
	switch {
	case errors.Is(work.Err(), context.DeadlineExceeded):
		outcome = "timeout"
	case work.Err() != nil:
		outcome = "transient"
	case errors.Is(err, studio.ErrIntegrity):
		outcome = "integrity"
	case errors.Is(err, studio.ErrCapacity):
		outcome = "resource_limit"
	case errors.As(err, &dataError) && (dataError.Code == "missing_key" || dataError.Code == "duplicate_key" || dataError.Code == "cardinality_limit"):
		outcome = dataError.Code
	case err != nil:
		outcome = "transient"
	}
	cancel()
	<-done
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if outcome != "succeeded" {
		result = nil
	}
	finish, stop := context.WithTimeout(ctx, 3*time.Second)
	defer stop()
	won, err := w.Store.PublishJob(finish, l, result, output, outcome)
	return won && outcome != "succeeded" && (outcome != "transient" || l.Number == 3), err
}
