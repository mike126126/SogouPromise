package main

import (
 "errors"
 "image"

 "github.com/makiuchi-d/gozxing/qrcode/decoder"
)

// decodeE1Grid is a narrow fallback for the original 224x224 black/white
// E1 PNG. Leave the normal perspective scanner in charge of camera images.
// Skip2 draws the QR grid, including its four-module quiet zone, by mapping
// each pixel to floor(pixel * numberOfModules / 224). The fractional pixel
// widths sometimes upset the finder detector. Recover that original grid
// from pixels, check its shape and decode with standard QR error correction.
// No payload guessing, QR regeneration, signature or authorization bypass.
func decodeE1Grid(img image.Image) (string, error) {
 const size = 224
 const border = 4
 invalid := errors.New("QR not found")
 b := img.Bounds()
 if b.Dx() != size || b.Dy() != size {
  return "", invalid
 }
 // This fallback is only for an opaque black/white raster; reject color,
 // antialiasing, and arbitrary camera photos rather than assume a grid.
 var pixels [size][size]bool
 for y := 0; y < size; y++ {
  for x := 0; x < size; x++ {
   r, g, bl, a := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
   if a != 0xffff || r != g || g != bl || (r != 0 && r != 0xffff) {
    return "", invalid
   }
   pixels[y][x] = r == 0
  }
 }
 // QR dimensions are 21 + 4*(version-1). E1's compact E1P1/E1P2 payload
 // is far below the capacity of version 12, and these grids have >2px/module.
 for n := 21; n <= 65; n += 4 {
  total := n + 2*border
  ratio := float64(total) / size
  grid := make([][]bool, total)
  valid := true
  for y := 0; y < total; y++ {
   grid[y] = make([]bool, total)
   py := int((float64(y)+0.5)/ratio)
   for x := 0; x < total; x++ {
    px := int((float64(x)+0.5)/ratio)
    grid[y][x] = pixels[py][px]
    if grid[y][x] && (x < border || y < border || x >= total-border || y >= total-border) {
     valid = false
    }
   }
  }
  if !valid {
   continue
  }
  // Require all three finder squares in their proper locations.
  finder := func(x, y int) bool {
   for dy := 0; dy < 7; dy++ {
    for dx := 0; dx < 7; dx++ {
     black := dx == 0 || dy == 0 || dx == 6 || dy == 6 ||
      (dx >= 2 && dx <= 4 && dy >= 2 && dy <= 4)
     if grid[y+dy][x+dx] != black {
      return false
     }
    }
   }
   return true
  }
  if !finder(border, border) || !finder(border+n-7, border) || !finder(border, border+n-7) {
   continue
  }
  // Confirm the candidate explains the complete original raster before
  // decoding. This rejects an incorrect dimension or malformed module grid.
  for y := 0; y < size && valid; y++ {
   gy := int(float64(y)*ratio)
   for x := 0; x < size; x++ {
    gx := int(float64(x)*ratio)
    if grid[gy][gx] != pixels[y][x] {
     valid = false
     break
    }
   }
  }
  if !valid {
   continue
  }
  modules := make([][]bool, n)
  for y := range modules {
   modules[y] = append([]bool(nil), grid[y+border][border:border+n]...)
  }
  result, err := decoder.NewDecoder().DecodeBoolMapWithoutHint(modules)
  if err != nil || result == nil {
   continue
  }
  text := result.GetText()
  if _, err = expandDescriptor(text); err == nil {
   return text, nil
  }
 }
 return "", invalid
}
