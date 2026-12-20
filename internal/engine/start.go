package engine

import "context"

// A start resolves its link before the library has a task for it, and a
// magnet can take minutes to name its files. Pause and Remove find no task to
// act on in that time, so they leave a mark on the start instead, and the
// start reads it before it hands the task over.

// start is one Start between its call and the task's creation in the library.
// ready is closed when it ends either way. creating is set once the marks have
// been read; from then on Pause and Remove wait for ready and find the task.
// ctx ends with the start or on its Remove, and the library then drops a
// torrent resolved under it that was not created. A pause ends it as well
// unless the link is a torrent, and halted records that.
type start struct {
	ready    chan struct{}
	ctx      context.Context
	cancel   context.CancelFunc
	torrent  bool
	creating bool
	paused   bool
	halted   bool
	removed  bool
}

func (e *Engine) beginStart(j Job, torrent bool) *start {
	s := &start{ready: make(chan struct{}), torrent: torrent}
	s.ctx, s.cancel = context.WithCancel(e.ctx)
	e.mu.Lock()
	e.starting[j.TaskID] = s
	e.mu.Unlock()
	return s
}

// pause marks s paused. An HTTP resolve has the library read the file ahead
// into the temp folder until Create takes it, which a slow answer about
// further sources can hold off for a long time, so the resolve is closed
// rather than left running. Naming a torrent's files fetches none of them and
// can take minutes to redo, so a torrent goes on resolving.
func (s *start) pause() {
	s.paused = true
	if !s.torrent {
		s.halted = true
		s.cancel()
	}
}

// startEnded marks a start as over, mapped or given up.
func (e *Engine) startEnded(taskID string, s *start) {
	e.mu.Lock()
	if e.starting[taskID] == s {
		delete(e.starting, taskID)
	}
	if !e.creatingLocked() {
		clear(e.early)
	}
	e.mu.Unlock()
	s.cancel()
	close(s.ready)
}

// created maps the library's task gid to j's task. The library starts the
// transfer inside Create, so a short one can end before gid is known. onEvent
// keeps that end in early, and it is passed on here.
func (e *Engine) created(j Job, gid string) {
	e.mu.Lock()
	e.toKL[gid] = j.TaskID
	e.toGopeed[j.TaskID] = gid
	e.jobs[j.TaskID] = j
	ev := e.early[gid]
	delete(e.early, gid)
	e.mu.Unlock()
	if ev != nil {
		e.onEvent(ev)
	}
}

// creatingLocked reports whether a start may be inside Create, with a task id
// onEvent cannot map yet. Caller holds e.mu.
func (e *Engine) creatingLocked() bool {
	for _, s := range e.starting {
		if s.creating {
			return true
		}
	}
	return false
}

// proceed reports whether start s of j goes on to create its task or report
// its failure. A start removed meanwhile ends silently, and one paused
// meanwhile is parked for Resume to start again. It reads s rather than the
// task's entry, which a start after a Remove has taken over.
func (e *Engine) proceed(s *start, j Job) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.proceedLocked(s, j)
}

func (e *Engine) proceedLocked(s *start, j Job) bool {
	switch {
	case s.creating:
		return true
	case e.closed:
		// Close waits only for the starts already creating their task.
		return false
	case s.removed:
		return false
	case s.paused:
		e.parked[j.TaskID] = j
		return false
	}
	s.creating = true
	return true
}

// resolved is proceed for a start that has resolved its link under s.ctx, or
// failed to. again is set when a pause closed that resolve and a Resume came
// before the start got here: the start then resolves once more, under a fresh
// s.ctx.
func (e *Engine) resolved(s *start, j Job) (onward, again bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if s.halted && !s.paused && !s.removed {
		s.halted = false
		s.ctx, s.cancel = context.WithCancel(e.ctx)
		return false, true
	}
	return e.proceedLocked(s, j), false
}

// markStart applies mark to the task's start if it has not read its marks yet,
// and reports whether it did. A start already creating its task is waited for,
// so the caller then finds the task mapped.
func (e *Engine) markStart(taskID string, mark func(*start)) bool {
	e.mu.Lock()
	s := e.starting[taskID]
	if s == nil {
		e.mu.Unlock()
		return false
	}
	if !s.creating {
		mark(s)
		e.mu.Unlock()
		return true
	}
	e.mu.Unlock()
	select {
	case <-s.ready:
	case <-e.done:
	}
	return false
}

// unpark starts a parked task again, and reports whether there was one.
func (e *Engine) unpark(taskID string) bool {
	e.mu.Lock()
	j, ok := e.parked[taskID]
	delete(e.parked, taskID)
	e.mu.Unlock()
	if ok {
		e.Start(j)
	}
	return ok
}
