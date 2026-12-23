package main

import (
	"io"
	"sync"
)

// The command must never wait for the filter. After it exits, its pipe is
// read only for a short time, and anything still unread would be lost. The
// pump empties the pipe at once and hands the data on in order.
const pumpLimit = 64 << 20 // beyond this the command is slowed down instead

type pump struct {
	mu     sync.Mutex
	change *sync.Cond
	out    io.Writer
	queue  [][]byte
	size   int
	closed bool
	err    error
	done   chan struct{}
}

func newPump(out io.Writer) *pump {
	p := &pump{out: out, done: make(chan struct{})}
	p.change = sync.NewCond(&p.mu)
	go p.run()
	return p
}

func (p *pump) run() {
	defer close(p.done)
	p.mu.Lock()
	defer p.mu.Unlock()
	for {
		for len(p.queue) == 0 && !p.closed {
			p.change.Wait()
		}
		if len(p.queue) == 0 {
			return
		}
		data := p.queue[0]
		p.queue = p.queue[1:]
		if p.err == nil {
			p.mu.Unlock()
			_, err := p.out.Write(data)
			p.mu.Lock()
			p.err = err
		}
		p.size -= len(data)
		p.change.Broadcast()
	}
}

func (p *pump) Write(data []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for p.size >= pumpLimit && p.err == nil {
		p.change.Wait()
	}
	if p.err != nil {
		return 0, p.err
	}
	p.queue = append(p.queue, append([]byte(nil), data...))
	p.size += len(data)
	p.change.Broadcast()
	return len(data), nil
}

// Close returns when everything has been handed on.
func (p *pump) Close() error {
	p.mu.Lock()
	p.closed = true
	p.change.Broadcast()
	p.mu.Unlock()
	<-p.done
	return p.err
}
