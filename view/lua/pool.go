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
	mu sync.Mutex

	idle   []*hexlua.Environment
	all    map[*hexlua.Environment]struct{}
	closed bool
	init   func() (*hexlua.Environment, error)
}

func newStatePool(init func() (*hexlua.Environment, error)) *statePool {
	return &statePool{
		all:  map[*hexlua.Environment]struct{}{},
		init: init,
	}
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

// borrow returns an idle state or creates and initializes a new one.
func (p *statePool) borrow() (*hexlua.Environment, error) {
	p.mu.Lock()

	if p.closed {
		p.mu.Unlock()

		return nil, errors.New("lua environment is closed")
	}

	if n := len(p.idle); n > 0 {
		env := p.idle[n-1]
		p.idle = p.idle[:n-1]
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
	p.mu.Unlock()

	return env, nil
}

// release returns a borrowed state to the idle list, or closes it if the pool
// has already been closed.
func (p *statePool) release(env *hexlua.Environment) {
	p.mu.Lock()
	if p.closed {
		delete(p.all, env)
		p.mu.Unlock()
		_ = env.Close()

		return
	}

	p.idle = append(p.idle, env)
	p.mu.Unlock()
}

// close releases every Lua environment owned by the pool. It is safe to call
// more than once.
func (p *statePool) close() error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()

		return nil
	}

	p.closed = true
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
