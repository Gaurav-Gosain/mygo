//go:build darwin

package metal

import "testing"

// TestPrewarmGivesItsPipelines checks that a renderer takes the library and
// pipelines Prewarm made, the same objects, rather than make them again.
func TestPrewarmGivesItsPipelines(t *testing.T) {
	Prewarm()
	r, err := newRenderer()
	if err != nil {
		t.Skip(err)
	}
	defer r.Release()
	<-warm.done
	if warm.r == nil {
		t.Fatal("Prewarm made nothing")
	}
	f := &r.formats[0]
	if r.lib != 0 || f.pipeline != 0 {
		t.Fatal("the renderer had pipelines before it made them")
	}
	pool(func() { err = r.makePipelines(f) })
	if err != nil {
		t.Fatal(err)
	}
	if r.lib != warm.r.lib || f.pipeline != warm.f.pipeline || f.holePipe != warm.f.holePipe || f.blurPipe != warm.f.blurPipe {
		t.Errorf("the renderer made its own library or pipelines, not those Prewarm made")
	}
	if f.opaquePipe == 0 || f.downPipe == 0 {
		t.Errorf("the renderer took no opaque or down pipeline")
	}
}
