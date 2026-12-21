package canvas

import (
	"sdmm/internal/app/render"
	"sdmm/internal/app/window"

	"github.com/SpaiR/imgui-go"
	"github.com/go-gl/gl/v3.3-core/gl"
	"github.com/rs/zerolog/log"
)

type Color struct {
	R, G, B, A float32
}

// renderTarget is an offscreen texture which a single canvas layer is drawn into
type renderTarget struct {
	frameBuffer uint32
	texture     uint32

	internalFormat int32
	format         uint32
}

func (t *renderTarget) create(width, height float32) {
	t.dispose()

	gl.GenFramebuffers(1, &t.frameBuffer)
	gl.GenTextures(1, &t.texture)

	gl.BindTexture(gl.TEXTURE_2D, t.texture)
	// The storage is filled by the layer's clear, so there is no need to provide any data.
	gl.TexImage2D(gl.TEXTURE_2D, 0, t.internalFormat, int32(width), int32(height), 0, t.format, gl.UNSIGNED_BYTE, nil)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.NEAREST)
	gl.BindTexture(gl.TEXTURE_2D, 0)

	gl.BindFramebuffer(gl.FRAMEBUFFER, t.frameBuffer)
	gl.FramebufferTexture2D(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0, gl.TEXTURE_2D, t.texture, 0)
	gl.BindFramebuffer(gl.FRAMEBUFFER, 0)
}

// bind makes the target ready to be drawn into.
func (t *renderTarget) bind(width, height float32) {
	gl.BindFramebuffer(gl.FRAMEBUFFER, t.frameBuffer)
	gl.Viewport(0, 0, int32(width), int32(height))
}

func (t *renderTarget) clear(width, height float32, color Color) {
	t.bind(width, height)
	gl.ClearColor(color.R, color.G, color.B, color.A)
	gl.Clear(gl.COLOR_BUFFER_BIT)
}

func (t *renderTarget) dispose() {
	if t.frameBuffer != 0 {
		gl.DeleteFramebuffers(1, &t.frameBuffer)
		t.frameBuffer = 0
	}
	if t.texture != 0 {
		gl.DeleteTextures(1, &t.texture)
		t.texture = 0
	}
}

// The map is drawn into its own texture and gets cached and gets redrawn when the map data/ the camera has changed. overlay on top
type Canvas struct {
	render *render.Render

	width, height float32

	mapTarget   renderTarget
	finalTarget renderTarget

	ClearColor Color
}

func (c *Canvas) Texture() uint32 {
	return c.finalTarget.texture
}

func (c *Canvas) Render() *render.Render {
	return c.render
}

func (c *Canvas) ReadPixels() []byte {
	var pixels = make([]byte, int(c.width*c.height*4))
	gl.BindTexture(gl.TEXTURE_2D, c.Texture())
	gl.GetTexImage(gl.TEXTURE_2D, 0, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(pixels))
	gl.BindTexture(gl.TEXTURE_2D, 0)
	return pixels
}

func (c *Canvas) Dispose() {
	// Run later: clearing now would show artifacts for one frame.
	window.RunLater(func() {
		log.Print("disposing...")
		c.mapTarget.dispose()
		c.finalTarget.dispose()
		c.render.Dispose()
		log.Print("disposed")
	})
}

func New() *Canvas {
	return &Canvas{
		render: render.New(),
		// these are solid coloured
		mapTarget:   renderTarget{internalFormat: gl.RGB, format: gl.RGB},
		finalTarget: renderTarget{internalFormat: gl.RGB, format: gl.RGB},
		ClearColor:  Color{.25, .25, .5, 1},
	}
}

func (c *Canvas) Process(size imgui.Vec2) {
	if c.updateTextures(size.X, size.Y) {
		// Fresh textures hold undefined content, so both layers must be drawn.
		c.render.InvalidateLayers()
	}

	mapDirty, overlayDirty := c.render.PrepareLayers(size.X, size.Y)

	if mapDirty {
		c.mapTarget.clear(size.X, size.Y, c.ClearColor)
		c.render.DrawMap(size.X, size.Y)
	}

	if mapDirty || overlayDirty {
		// overlay over our map
		c.blitMapToFinal(size.X, size.Y)
		c.finalTarget.bind(size.X, size.Y)
		c.render.DrawOverlay(size.X, size.Y)
	}

	gl.BindFramebuffer(gl.FRAMEBUFFER, 0)
	c.render.FinishFrame()
}

func (c *Canvas) updateTextures(width, height float32) bool {
	if c.width == width && c.height == height && c.mapTarget.texture != 0 {
		return false
	}

	c.width, c.height = width, height
	c.mapTarget.create(width, height)
	c.finalTarget.create(width, height)
	return true
}

// copies the cached map texture into the final tex
func (c *Canvas) blitMapToFinal(width, height float32) {
	w, h := int32(width), int32(height)
	gl.BindFramebuffer(gl.READ_FRAMEBUFFER, c.mapTarget.frameBuffer)
	gl.BindFramebuffer(gl.DRAW_FRAMEBUFFER, c.finalTarget.frameBuffer)
	gl.BlitFramebuffer(0, 0, w, h, 0, 0, w, h, gl.COLOR_BUFFER_BIT, gl.NEAREST)
	gl.BindFramebuffer(gl.FRAMEBUFFER, 0)
}
