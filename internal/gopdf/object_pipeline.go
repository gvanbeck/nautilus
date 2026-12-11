package gopdf

import (
	"bytes"
	"sync"
)

// parallelObj reports whether obj is serialized on a worker goroutine: the
// page content streams (built and deflated), the embedded font programs
// (subset and deflated) and the ToUnicode CMaps. Together they are nearly all
// the work of writing a PDF, and their write methods only read the document,
// which nobody changes while it is written.
func parallelObj(obj IObj) bool {
	switch obj.(type) {
	case *ContentObj, *PdfDictionaryObj, *UnicodeMap:
		return true
	}
	return false
}

// objectPipeline serializes the parallelObj objects of a document on worker
// goroutines while the writer emits all objects in order. At most `workers`
// objects are being serialized or wait to be written at any time, so the
// memory held stays bounded however many pages there are.
//
// A nil *objectPipeline writes everything inline.
type objectPipeline struct {
	objs []IObj
	// out holds the serialized objects by index, nil for an object written
	// inline. The slice does not change once the pipeline runs; workers
	// fill in their own entry.
	out   []*objOutput
	slots chan struct{} // one per object being serialized or waiting
	stop  chan struct{}
	wg    sync.WaitGroup
}

// objOutput is one serialized object.
type objOutput struct {
	buf      *bytes.Buffer
	err      error
	panicked bool
	panicVal any
	done     chan struct{}
	// taken is set when the writer took the object over; only the writer's
	// goroutine reads or writes it.
	taken bool
}

// release returns the buffer to the pool.
func (o *objOutput) release() {
	if o.buf != nil {
		PutBuffer(o.buf)
		o.buf = nil
	}
}

// startObjectPipeline starts serializing objs ahead of the writer, or
// returns nil when there is too little to share between workers.
func startObjectPipeline(objs []IObj, workers int) *objectPipeline {
	if workers < 2 {
		return nil
	}
	var queue []int
	for i, obj := range objs {
		if parallelObj(obj) {
			queue = append(queue, i)
		}
	}
	if len(queue) < 2 {
		return nil
	}
	p := &objectPipeline{
		objs:  objs,
		out:   make([]*objOutput, len(objs)),
		slots: make(chan struct{}, workers),
		stop:  make(chan struct{}),
	}
	for _, i := range queue {
		p.out[i] = &objOutput{done: make(chan struct{})}
	}
	p.wg.Add(1)
	go p.dispatch(queue)
	return p
}

// dispatch starts a worker per queued object, in order, as slots free up.
func (p *objectPipeline) dispatch(queue []int) {
	defer p.wg.Done()
	for _, i := range queue {
		select {
		case p.slots <- struct{}{}:
		case <-p.stop:
			return
		}
		p.wg.Add(1)
		go p.serialize(i)
	}
}

// serialize writes object i into a buffer of its own. A panic is kept and
// raised again on the writer's goroutine by take, where the caller of
// WriteTo can recover it as before.
func (p *objectPipeline) serialize(i int) {
	o := p.out[i]
	defer p.wg.Done()
	defer close(o.done)
	defer func() {
		if v := recover(); v != nil {
			o.panicked, o.panicVal = true, v
		}
	}()
	o.buf = GetBuffer()
	o.err = p.objs[i].write(o.buf, i+1)
}

// take waits for object i when the pipeline serializes it and hands it over;
// the caller writes and releases it. ok is false for an object to write
// inline.
func (p *objectPipeline) take(i int) (o *objOutput, ok bool) {
	if p == nil || p.out[i] == nil || p.out[i].taken {
		return nil, false
	}
	o = p.out[i]
	o.taken = true
	<-o.done
	<-p.slots
	if o.panicked {
		panic(o.panicVal)
	}
	return o, true
}

// close stops dispatching, waits until no worker runs any more and releases
// the objects that were serialized but not taken (after an error). Once it
// returns no goroutine of the pipeline touches the document.
func (p *objectPipeline) close() {
	if p == nil {
		return
	}
	close(p.stop)
	p.wg.Wait()
	for _, o := range p.out {
		if o != nil && !o.taken {
			o.release()
		}
	}
}
