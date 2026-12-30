// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"bytes"
	"image"
	"image/jpeg"
)

// bgraToResizedRGBA converts a top-down 32-bit BGRA buffer into an image.RGBA
// capped at maxWidth pixels wide. Uses 1:1 copy when no resize is needed and
// bilinear filtering when downscaling so text stays crisp at fullscreen.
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
	if dstW == srcW && dstH == srcH {
		for y := 0; y < srcH; y++ {
			sRow := y * srcW * 4
			dRow := y * dst.Stride
			for x := 0; x < srcW; x++ {
				si := sRow + x*4
				di := dRow + x*4
				dst.Pix[di+0] = src[si+2] // R
				dst.Pix[di+1] = src[si+1] // G
				dst.Pix[di+2] = src[si+0] // B
				dst.Pix[di+3] = 255       // A
			}
		}
		return dst
	}

	xRatio := float64(srcW-1) / float64(dstW)
	yRatio := float64(srcH-1) / float64(dstH)
	for y := 0; y < dstH; y++ {
		gy := float64(y) * yRatio
		y0 := int(gy)
		y1 := y0 + 1
		if y1 >= srcH {
			y1 = srcH - 1
		}
		wy := gy - float64(y0)
		wy0 := 1.0 - wy
		row0 := y0 * srcW * 4
		row1 := y1 * srcW * 4
		dRow := y * dst.Stride
		for x := 0; x < dstW; x++ {
			gx := float64(x) * xRatio
			x0 := int(gx)
			x1 := x0 + 1
			if x1 >= srcW {
				x1 = srcW - 1
			}
			wx := gx - float64(x0)
			wx0 := 1.0 - wx

			i00 := row0 + x0*4
			i10 := row0 + x1*4
			i01 := row1 + x0*4
			i11 := row1 + x1*4

			w00 := wx0 * wy0
			w10 := wx * wy0
			w01 := wx0 * wy
			w11 := wx * wy

			di := dRow + x*4
			dst.Pix[di+0] = uint8(float64(src[i00+2])*w00 + float64(src[i10+2])*w10 + float64(src[i01+2])*w01 + float64(src[i11+2])*w11)
			dst.Pix[di+1] = uint8(float64(src[i00+1])*w00 + float64(src[i10+1])*w10 + float64(src[i01+1])*w01 + float64(src[i11+1])*w11)
			dst.Pix[di+2] = uint8(float64(src[i00+0])*w00 + float64(src[i10+0])*w10 + float64(src[i01+0])*w01 + float64(src[i11+0])*w11)
			dst.Pix[di+3] = 255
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
