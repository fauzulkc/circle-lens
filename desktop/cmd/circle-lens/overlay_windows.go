//go:build windows

package main

// The overlay is the one window the lens lives in: topmost, click-through, never focused, with
// per-pixel alpha, and left out of screen captures so the capture thread sees what is behind it.
// internal/render draws each frame straight into its DIB; UpdateLayeredWindow puts it on screen.
//
// Windows 10 refuses to leave a window drawn with UpdateLayeredWindow out of captures, but accepts the
// same window once it uses SetLayeredWindowAttributes instead. There the overlay is `blended`: the frame
// is copied into the window, and DWM blends it by its own alpha because the window's frame is extended
// over all of it (DwmExtendFrameIntoClientArea). It looks the same and stays click-through. That window
// covers the whole desktop and stays still; only the lens in it moves (putBlended).

import (
	"fmt"
	"image"
	"math"
	"unsafe"

	"circlelens/internal/lens"
	"circlelens/internal/render"
)

type overlay struct {
	window   uintptr
	excluded bool // Windows leaves it out of captures
	blended  bool // painted with BitBlt and blended by DWM, not UpdateLayeredWindow (Windows 10)
	shown    bool
	canvas   *dib
	place    rect            // where a blended overlay is: the whole desktop, every monitor
	drawn    image.Rectangle // where the lens is in it
	patch    *dib            // what one step of the lens changes there
	label    *render.Image
	labelKey string
	renderer render.Renderer
}

func newOverlay(module uintptr) (*overlay, bool) {
	className := wide(instance + "Overlay")
	class := windowClassEx{WndProc: procDefWindowProc.Addr(), Instance: module, ClassName: className}
	class.Size = uint32(unsafe.Sizeof(class))
	procRegisterClassEx.Call(uintptr(unsafe.Pointer(&class)))
	style := uintptr(wsExTopmost | wsExLayered | wsExTransparent | wsExToolWindow | wsExNoActivate)
	window, _, _ := procCreateWindowEx.Call(style, uintptr(unsafe.Pointer(className)), 0, wsPopup, 0, 0, 1, 1, 0, 0, module, 0)
	if window == 0 {
		return nil, false
	}
	o := &overlay{window: window}
	ok, _, _ := procSetWindowDisplayAff.Call(window, wdaExcludeFromCapture)
	if o.excluded = ok != 0; !o.excluded {
		o.blend()
	}
	return o, true
}

// blend makes the overlay blended, if Windows then leaves it out of captures. If not, it stays as it was,
// and the lens shows a still of the screen. Before Windows 10 version 2004 it doesn't try: there Windows
// accepts the call but shows the window black in captures, so a live lens would magnify itself, black.
func (o *overlay) blend() {
	if build := windowsBuild(); build < windows10Version2004 {
		debugLog("Windows build %d cannot leave the lens out of captures: it will show a still of the screen", build)
		return
	}
	procSetLayeredWindowAttributes.Call(o.window, 0, 255, lwaAlpha)
	// The exclusion comes last: left on a window that goes back to UpdateLayeredWindow, it turns it black in captures.
	if result := o.extendFrame(-1); result < 0 {
		debugLog("DwmExtendFrameIntoClientArea failed (%#x): the lens will show a still of the screen", uint32(result))
	} else if ok, _, err := procSetWindowDisplayAff.Call(o.window, wdaExcludeFromCapture); ok == 0 {
		debugLog("cannot leave the lens out of captures (%v): it will show a still of the screen", err)
	} else {
		o.excluded, o.blended = true, true
		// Covering the desktop doesn't make it a full-screen app, for which Windows would lower the taskbar.
		procSetProp.Call(o.window, uintptr(unsafe.Pointer(wide("NonRudeHWND"))), 1)
		debugLog("DWM blends the lens: this Windows doesn't leave an UpdateLayeredWindow window out of captures")
		return
	}
	o.extendFrame(0)
	// UpdateLayeredWindow works again only once the layered style has been taken off and put back.
	style, _, _ := procGetWindowLongPtr.Call(o.window, gwlExStyle)
	procSetWindowLongPtr.Call(o.window, gwlExStyle, style&^wsExLayered)
	procSetWindowLongPtr.Call(o.window, gwlExStyle, style)
}

// extendFrame extends the window's frame by margin on every side (-1: over the whole window, which has DWM
// use the alpha of what is painted there). It returns the HRESULT.
func (o *overlay) extendFrame(margin int32) int32 {
	margins := [4]int32{margin, margin, margin, margin}
	result, _, _ := procDwmExtendFrame.Call(o.window, uintptr(unsafe.Pointer(&margins)))
	return int32(result)
}

// draw composes one frame around the capture's pointer and puts it on screen.
func (o *overlay) draw(capture *render.Capture, frame lens.Frame, radiusDip float64, theme render.Theme, dark bool, zoom float64, closeHint string, convexRim bool) {
	scale := capture.Scale
	radius := math.Round(radiusDip * scale)
	side := render.Side(radius, scale)
	if o.canvas == nil || o.canvas.Width != side {
		if o.canvas != nil {
			o.canvas.Close()
		}
		var ok bool
		if o.canvas, ok = newDIB(side, side); !ok {
			o.canvas = nil
			return
		}
	}
	canvas := &render.Image{Pixels: o.canvas.Pixels, Width: side, Height: side}
	o.renderer.Compose(canvas, capture, render.Scene{Frame: frame, Radius: radius, Theme: theme, Label: o.labelFor(zoom, closeHint, scale, dark, theme), EdgeRamp: convexRim})
	saveFrame(canvas)

	pad := float64(render.Pad(scale))
	destination := point{int32(math.Floor(capture.PointerX - radius - pad)), int32(math.Floor(capture.PointerY - radius - pad))}
	if o.blended {
		o.putBlended(destination)
		return
	}
	dimensions := size{int32(side), int32(side)}
	origin := point{}
	blend := blendFunction{SourceConstantAlpha: 255, AlphaFormat: acSrcAlpha}
	procUpdateLayeredWindow.Call(o.window, 0, uintptr(unsafe.Pointer(&destination)), uintptr(unsafe.Pointer(&dimensions)), o.canvas.dc,
		uintptr(unsafe.Pointer(&origin)), 0, uintptr(unsafe.Pointer(&blend)), ulwAlpha)
	if !o.shown {
		procShowWindow.Call(o.window, swShowNoActivate)
		procSetWindowPos.Call(o.window, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
		o.shown = true
	}
}

// putBlended puts the canvas on screen in a blended overlay. Moving a window and painting it reach the
// screen in different refreshes, so a lens that moved with its window would shake. Instead the window stays
// still, over the whole desktop, and a single copy both clears the lens where it was and draws it where it is.
func (o *overlay) putBlended(at point) {
	left, top := systemMetric(smXVirtualScreen), systemMetric(smYVirtualScreen)
	place := rect{left, top, left + systemMetric(smCxVirtualScreen), top + systemMetric(smCyVirtualScreen)}
	if !o.shown || o.place != place {
		o.extendFrame(-1) // again at each opening, in case DWM restarted since the last
		procSetWindowPos.Call(o.window, hwndTopmost, uintptr(left), uintptr(top), uintptr(place.Right-left), uintptr(place.Bottom-top), swpNoActivate|swpNoRedraw|swpShowWindow)
		o.empty()
		o.shown, o.place, o.drawn = true, place, image.Rectangle{}
	}

	canvas := o.canvas
	next := image.Rect(0, 0, canvas.Width, canvas.Height).Add(image.Pt(int(at.X-left), int(at.Y-top)))
	area := next.Union(o.drawn)
	if o.patch == nil || o.patch.Width < area.Dx() || o.patch.Height < area.Dy() {
		width, height := area.Dx(), area.Dy()
		if o.patch != nil {
			width, height = max(width, o.patch.Width), max(height, o.patch.Height)
			o.patch.Close()
		}
		var ok bool
		if o.patch, ok = newDIB(width, height); !ok {
			o.patch = nil
			return
		}
	}
	patch, corner := o.patch, next.Min.Sub(area.Min)
	for y := 0; y < area.Dy(); y++ {
		row := patch.Pixels[y*patch.Width*4:][:area.Dx()*4]
		clear(row)
		if line := y - corner.Y; line >= 0 && line < canvas.Height {
			copy(row[corner.X*4:], canvas.Pixels[line*canvas.Width*4:][:canvas.Width*4])
		}
	}
	window, _, _ := procGetDC.Call(o.window)
	procBitBlt.Call(window, uintptr(area.Min.X), uintptr(area.Min.Y), uintptr(area.Dx()), uintptr(area.Dy()), patch.dc, 0, 0, srcCopy)
	procReleaseDC.Call(o.window, window)
	o.drawn = next
}

// empty clears a blended overlay (every byte 0, so transparent). Windows clips the size to the window.
func (o *overlay) empty() {
	window, _, _ := procGetDC.Call(o.window)
	procBitBlt.Call(window, 0, 0, math.MaxInt16, math.MaxInt16, 0, 0, 0, blackness)
	procReleaseDC.Call(o.window, window)
}

func (o *overlay) hide() {
	if o.shown {
		if o.blended {
			o.empty() // it shows again before it's painted
		}
		procShowWindow.Call(o.window, swHide)
		o.shown = false
	}
}

// release frees the bitmaps and label; they are made again on the next open.
func (o *overlay) release() {
	if o.canvas != nil {
		o.canvas.Close()
		o.canvas = nil
	}
	if o.patch != nil {
		o.patch.Close()
		o.patch = nil
	}
	o.label, o.labelKey = nil, ""
	o.renderer = render.Renderer{}
}

// labelFor is the "1.8× · Shift twice" pill (the zoom, and the shortcut that closes it), drawn by GDI
// once per text, scale and theme.
func (o *overlay) labelFor(zoom float64, closeHint string, scale float64, dark bool, theme render.Theme) *render.Image {
	text := fmt.Sprintf("%.1f× · %s", zoom, closeHint)
	key := fmt.Sprintf("%s|%.2f|%v", text, scale, dark)
	if key == o.labelKey {
		return o.label
	}
	o.label, o.labelKey = drawLabel(text, scale, dark, theme), key
	return o.label
}

// drawLabel renders the pill from lens.css: surface background, 1px line border, muted 11px text,
// fully rounded. GDI draws the text; the shape and its anti-aliasing are drawn here.
func drawLabel(text string, scale float64, dark bool, theme render.Theme) *render.Image {
	line, muted := [3]byte{0xde, 0xdf, 0xe1}, [3]byte{0x4b, 0x55, 0x63}
	if dark {
		line, muted = [3]byte{0x3d, 0x3f, 0x46}, [3]byte{0xa1, 0xa1, 0xaa}
	}
	font, _, _ := procCreateFont.Call(uintptr(-int32(math.Round(11*scale))), 0, 0, 0, fwMedium, 0, 0, 0, defaultCharset, 0, 0, antialiasedQuality, 0, uintptr(unsafe.Pointer(wide("Segoe UI"))))
	if font == 0 {
		return nil
	}
	defer procDeleteObject.Call(font)
	textPointer := wide(text)
	length := uintptr(len([]rune(text)))

	measuring, ok := newDIB(1, 1)
	if !ok {
		return nil
	}
	previous, _, _ := procSelectObject.Call(measuring.dc, font)
	var extent size
	procGetTextExtentPoint32.Call(measuring.dc, uintptr(unsafe.Pointer(textPointer)), length, uintptr(unsafe.Pointer(&extent)))
	procSelectObject.Call(measuring.dc, previous)
	measuring.Close()

	height := int(math.Round(22 * scale))
	width := int(extent.CX) + int(math.Round(20*scale))
	pill, ok := newDIB(width, height)
	if !ok {
		return nil
	}
	defer pill.Close()
	surface := theme.Surface
	for i := 0; i < len(pill.Pixels); i += 4 {
		pill.Pixels[i], pill.Pixels[i+1], pill.Pixels[i+2], pill.Pixels[i+3] = surface[2], surface[1], surface[0], 255
	}
	previous, _, _ = procSelectObject.Call(pill.dc, font)
	procSetBkMode.Call(pill.dc, transparentBkMode)
	procSetTextColor.Call(pill.dc, uintptr(muted[0])|uintptr(muted[1])<<8|uintptr(muted[2])<<16)
	procTextOut.Call(pill.dc, uintptr((width-int(extent.CX))/2), uintptr((height-int(extent.CY))/2), uintptr(unsafe.Pointer(textPointer)), length)
	procSelectObject.Call(pill.dc, previous)
	procGdiFlush.Call()

	out := render.NewImage(width, height)
	half := float64(height) / 2
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			// A stadium: distance to its centre line, minus its half-height.
			along := math.Max(half, math.Min(float64(width)-half, px))
			edge := math.Hypot(px-along, py-half) - half
			coverage := math.Min(1, math.Max(0, 0.5-edge))
			if coverage == 0 {
				continue
			}
			onLine := math.Min(1, math.Max(0, edge+scale+0.5))
			i := (y*width + x) * 4
			for c := 0; c < 3; c++ {
				value := float64(pill.Pixels[i+c])*(1-onLine) + float64(line[2-c])*onLine
				out.Pixels[i+c] = byte(value*coverage + 0.5)
			}
			out.Pixels[i+3] = byte(coverage*255 + 0.5)
		}
	}
	return out
}
