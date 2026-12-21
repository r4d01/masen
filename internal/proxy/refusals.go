package proxy

import "sync"

// maxRefusals limits the memory that the refusal list uses. It is independent
// of the cap on what summary prints.
const maxRefusals = 100

type refusalKey struct {
	method, host string
	port         int
	reason       string
}

type refusals struct {
	mu     sync.Mutex
	list   []Refusal
	index  map[refusalKey]int
	others int
}

func (r *refusals) add(method, host string, port int, reason string) {
	k := refusalKey{method, host, port, reason}
	r.mu.Lock()
	defer r.mu.Unlock()
	if i, ok := r.index[k]; ok {
		r.list[i].Count++
		return
	}
	if len(r.list) >= maxRefusals {
		r.others++
		return
	}
	if r.index == nil {
		r.index = map[refusalKey]int{}
	}
	r.index[k] = len(r.list)
	r.list = append(r.list, Refusal{method, host, port, reason, 1})
}

func (r *refusals) get() ([]Refusal, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Refusal(nil), r.list...), r.others
}
