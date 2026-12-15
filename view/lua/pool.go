package lua

import (
	"errors"
	"sync"

	hexlua "github.com/jordanbrauer/hex/lua"
)

// statePool keeps reusable Lua environments for one directory scope. Each
// Lua function call borrows a state and returns it afterward; concurrent
// calls get separate states, so no gopher-lua LState is ever used by two
// goroutines at once. Idle states are kept until Loader.Close, so a call only
// executes the cached compiled scripts when a new state is initialized, not
// on every render.
type statePool struct {
	mu   sync.Mutex
	cond *sync.Cond

	idle   []*hexlua.Environment
	all    map[*hexlua.Environment]struct{}
	active int
	closed bool
	init   func() (*hexlua.Environment, error)
}

func newStatePool(init func() (*hexlua.Environment, error)) *statePool {
	p := &statePool{
		all:  map[*hexlua.Environment]struct{}{},
		init: init,
	}
	p.cond = sync.NewCond(&p.mu)

	return p
}

// seed installs an already initialized environment (the load-time discovery
// state) as the first idle pool entry.
func (p *statePool) seed(env *hexlua.Environment) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed {
		_ = env.Close()

		return
	}

	p.all[env] = struct{}{}
	p.idle = append(p.idle, env)
}

// borrow returns an idle state or creates and initializes a new one. A
// borrowed state counts as active so close waits for every in-flight Lua call
// to release before it closes environments.
func (p *statePool) borrow() (*hexlua.Environment, error) {
	p.mu.Lock()

	if p.closed {
		p.mu.Unlock()

		return nil, errors.New("lua environment is closed")
	}

	if n := len(p.idle); n > 0 {
		env := p.idle[n-1]
		p.idle = p.idle[:n-1]
		p.active++
		p.mu.Unlock()

		return env, nil
	}

	p.mu.Unlock()

	env, err := p.init()
	if err != nil {
		return nil, err
	}

	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		_ = env.Close()

		return nil, errors.New("lua environment is closed")
	}

	p.all[env] = struct{}{}
	p.active++
	p.mu.Unlock()

	return env, nil
}

// release returns a borrowed state to the idle list. During close it wakes
// the closer instead of returning the state to the idle list; close owns
// closing every environment once no calls remain active.
func (p *statePool) release(env *hexlua.Environment) {
	p.mu.Lock()

	if p.active > 0 {
		p.active--
	}

	if p.closed {
		p.cond.Broadcast()
		p.mu.Unlock()

		return
	}

	p.idle = append(p.idle, env)
	p.mu.Unlock()
}

// close waits for borrowed states to be released, then releases every Lua
// environment owned by the pool. It is safe to call more than once.
func (p *statePool) close() error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()

		return nil
	}

	p.closed = true
	for p.active > 0 {
		p.cond.Wait()
	}

	envs := make([]*hexlua.Environment, 0, len(p.all))

	for env := range p.all {
		envs = append(envs, env)
	}

	p.all = map[*hexlua.Environment]struct{}{}
	p.idle = nil
	p.mu.Unlock()

	var errs []error

	for _, env := range envs {
		if err := env.Close(); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}
