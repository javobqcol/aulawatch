// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"bytes"
	"image"
	"image/jpeg"
)

// resizeBGRA downsamples a top-down 32-bit BGRA buffer directly into an image.RGBA
// capped at maxWidth pixels wide (fast nearest-neighbor, zero extra deps).
func bgraToResizedRGBA(src []byte, srcW, srcH, maxWidth int) *image.RGBA {
	dstW, dstH := srcW, srcH
	if maxWidth > 0 && srcW > maxWidth {
		dstW = maxWidth
		dstH = srcH * maxWidth / srcW
		if dstH < 1 {
			dstH = 1
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	for y := 0; y < dstH; y++ {
		sy := y * srcH / dstH
		sRow := sy * srcW * 4
		dRow := y * dst.Stride
		for x := 0; x < dstW; x++ {
			sx := x * srcW / dstW
			si := sRow + sx*4
			di := dRow + x*4
			dst.Pix[di+0] = src[si+2] // R
			dst.Pix[di+1] = src[si+1] // G
			dst.Pix[di+2] = src[si+0] // B
			dst.Pix[di+3] = 255       // A
		}
	}
	return dst
}

func encodeJPEG(img image.Image, quality int) ([]byte, error) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
