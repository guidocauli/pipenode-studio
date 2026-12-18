// PipeNode Studio — Guido Cauli

package engine

import (
	"context"
	"testing"
	"time"
)

// La memoria conta come i core: una richiesta parte solo se entrambi bastano.
func TestPoolMemory(t *testing.T) {
	p := NewCPUPool(8)
	p.SetMemory(1000)
	ctx := context.Background()
	c1, m1, err := p.AcquireRes(ctx, 1, 800, 1)
	if err != nil || c1 != 1 || m1 != 800 {
		t.Fatalf("prima richiesta: %d %d %v", c1, m1, err)
	}
	got := make(chan bool)
	go func() {
		c, m, _ := p.AcquireRes(ctx, 1, 400, 1)
		p.ReleaseRes(c, m)
		got <- true
	}()
	select {
	case <-got:
		t.Fatal("memoria superata")
	case <-time.After(100 * time.Millisecond):
	}
	if p.MemInUse() != 800 || p.Waiting() != 1 {
		t.Fatalf("in uso %d, in attesa %d", p.MemInUse(), p.Waiting())
	}
	p.ReleaseRes(c1, m1)
	select {
	case <-got:
	case <-time.After(time.Second):
		t.Fatal("richiesta non partita dopo il rilascio")
	}
	// una richiesta più grande del pool si riduce al pool
	_, m, _ := p.AcquireRes(ctx, 1, 5000, 1)
	if m != 1000 {
		t.Fatalf("richiesta ridotta: %d", m)
	}
	p.ReleaseRes(1, m)
	// senza memoria impostata la memoria non conta
	q := NewCPUPool(2)
	if _, m, _ := q.AcquireRes(ctx, 1, 999999, 1); m != 0 {
		t.Fatalf("memoria contata senza limite: %d", m)
	}
}

// Una richiesta grande scavalcata troppe volte blocca il backfill e parte.
func TestPoolNoStarvation(t *testing.T) {
	p := NewCPUPool(4)
	ctx := context.Background()
	// un core sempre occupato da piccoli task che si alternano
	small, _ := p.Acquire(ctx, 1, 0)
	bigDone := make(chan bool)
	go func() {
		got, _ := p.Acquire(ctx, 4, 0) // grande, stessa priorità
		p.Release(got)
		bigDone <- true
	}()
	time.Sleep(50 * time.Millisecond)
	stop := make(chan bool)
	go func() {
		for {
			select {
			case <-stop:
				return
			default:
			}
			// piccoli task in arrivo continuo: senza protezione scavalcherebbero sempre il grande
			c, err := p.Acquire(ctx, 1, 0)
			if err != nil {
				return
			}
			time.Sleep(time.Millisecond)
			p.Release(c)
		}
	}()
	time.Sleep(50 * time.Millisecond)
	p.Release(small)
	select {
	case <-bigDone:
	case <-time.After(5 * time.Second):
		t.Fatal("la richiesta grande non è mai partita")
	}
	close(stop)
}
