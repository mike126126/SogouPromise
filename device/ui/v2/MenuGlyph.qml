import QtQuick 2.9

// Flat minimalist Qt 5.9.4 Canvas glyphs for the 2x2 paged menu and placeholders.
// Pure 2D vector drawing (no QtSvg dependency, ES5-compatible).
Canvas {
    id: glyph
    property string kind: ""
    property string accentColor: "#000000"
    onKindChanged: requestPaint()
    onAccentColorChanged: requestPaint()
    onWidthChanged: requestPaint()
    onHeightChanged: requestPaint()
    onPaint: {
        var c = getContext("2d")
        c.clearRect(0, 0, width, height)
        c.save()
        c.scale(width / 56, height / 56)
        var white = "#FFFFFF"
        var accent = glyph.accentColor || "#000000"
        c.lineCap = "round"
        c.lineJoin = "round"

        function rrect(x, y, w, h, r) {
            c.beginPath()
            c.moveTo(x + r, y)
            c.lineTo(x + w - r, y)
            c.quadraticCurveTo(x + w, y, x + w, y + r)
            c.lineTo(x + w, y + h - r)
            c.quadraticCurveTo(x + w, y + h, x + w - r, y + h)
            c.lineTo(x + r, y + h)
            c.quadraticCurveTo(x, y + h, x, y + h - r)
            c.lineTo(x, y + r)
            c.quadraticCurveTo(x, y, x + r, y)
            c.closePath()
        }
        function vbar(x, y1, y2, w, col) {
            c.strokeStyle = col
            c.lineWidth = w
            c.beginPath()
            c.moveTo(x, y1)
            c.lineTo(x, y2)
            c.stroke()
        }
        function hline(x1, x2, y, w, col) {
            c.strokeStyle = col
            c.lineWidth = w
            c.beginPath()
            c.moveTo(x1, y)
            c.lineTo(x2, y)
            c.stroke()
        }
        function dot(x, y, r, col) {
            c.fillStyle = col
            c.beginPath()
            c.arc(x, y, r, 0, 2 * Math.PI, false)
            c.fill()
        }

        switch (kind) {
        case "files":
            // Audio waveform bars on left
            var wy = [[8, 22, 31], [14, 15, 38], [20, 9, 41], [26, 17, 34], [32, 12, 26], [38, 18, 24]]
            for (var i = 0; i < wy.length; i++) {
                vbar(wy[i][0], wy[i][1], wy[i][2], 3.2, white)
            }
            // Small file list card at bottom-right
            rrect(27, 25, 22, 23, 4)
            c.fillStyle = white
            c.fill()
            dot(32.5, 32, 1.6, accent)
            hline(36.5, 44, 32, 2.5, accent)
            dot(32.5, 37, 1.6, accent)
            hline(36.5, 44, 37, 2.5, accent)
            dot(32.5, 42, 1.6, accent)
            hline(36.5, 44, 42, 2.5, accent)
            break

        case "recordSettings":
            // Microphone on left
            rrect(11, 8, 12, 22, 6)
            c.fillStyle = white
            c.fill()
            c.strokeStyle = white
            c.lineWidth = 3.0
            c.beginPath()
            c.arc(17, 24, 9.5, 0.15, Math.PI - 0.15, false)
            c.stroke()
            vbar(17, 34, 42, 3.0, white)
            hline(11, 23, 42, 3.0, white)
            // Three equalizer sliders on right
            var sliders = [[21, 41], [31, 33], [41, 43]]
            for (var s = 0; s < sliders.length; s++) {
                var sy = sliders[s][0]
                var kx = sliders[s][1]
                hline(29, 49, sy, 2.8, white)
                dot(kx, sy, 4.0, accent)
                c.strokeStyle = white
                c.lineWidth = 2.6
                c.beginPath()
                c.arc(kx, sy, 3.6, 0, 2 * Math.PI, false)
                c.stroke()
            }
            break

        case "music":
            // Bold beamed eighth note
            c.fillStyle = white
            c.save()
            c.translate(15, 40)
            c.rotate(-0.30)
            c.beginPath()
            c.scale(1.0, 0.72)
            c.arc(0, 0, 7.6, 0, 2 * Math.PI, false)
            c.fill()
            c.restore()

            c.save()
            c.translate(38, 35)
            c.rotate(-0.30)
            c.beginPath()
            c.scale(1.0, 0.72)
            c.arc(0, 0, 7.6, 0, 2 * Math.PI, false)
            c.fill()
            c.restore()

            c.fillStyle = white
            c.fillRect(19.5, 13, 4.6, 27)
            c.fillRect(42.5, 8, 4.6, 27)
            c.beginPath()
            c.moveTo(19.5, 13)
            c.lineTo(47.1, 7)
            c.lineTo(47.1, 14.5)
            c.lineTo(19.5, 20.5)
            c.closePath()
            c.fill()
            break

        case "cloud":
            // Solid white cloud silhouette
            c.fillStyle = white
            dot(16, 33, 9.5, white)
            dot(25, 23, 12.5, white)
            dot(37, 29, 9.5, white)
            dot(41, 35, 7.5, white)
            c.fillRect(16, 32, 25, 10.5)
            // Circular sync arrows carved in accent color
            c.strokeStyle = accent
            c.lineWidth = 3.2
            c.beginPath()
            c.arc(28, 30, 8.2, Math.PI * 1.12, Math.PI * 1.92, false)
            c.stroke()
            c.beginPath()
            c.arc(28, 30, 8.2, Math.PI * 0.12, Math.PI * 0.92, false)
            c.stroke()
            // Upper arrowhead
            c.fillStyle = accent
            c.beginPath()
            c.moveTo(39.0, 28.0)
            c.lineTo(35.0, 23.8)
            c.lineTo(32.5, 29.0)
            c.closePath()
            c.fill()
            // Lower arrowhead
            c.beginPath()
            c.moveTo(17.0, 32.0)
            c.lineTo(21.0, 36.2)
            c.lineTo(23.5, 31.0)
            c.closePath()
            c.fill()
            break

        case "sysSettings":
            // Bold solid white 8-tooth gear
            c.save()
            c.translate(28, 28)
            c.fillStyle = white
            for (var t = 0; t < 8; t++) {
                c.save()
                c.rotate(t * Math.PI / 4)
                c.beginPath()
                c.moveTo(-4.2, -23.5)
                c.lineTo(4.2, -23.5)
                c.lineTo(6.2, -16.0)
                c.lineTo(-6.2, -16.0)
                c.closePath()
                c.fill()
                c.restore()
            }
            dot(0, 0, 17.5, white)
            dot(0, 0, 11.2, accent)
            dot(0, 0, 8.2, white)
            dot(0, 0, 4.4, accent)
            c.restore()
            break

        case "memo":
            // Spiral notebook body
            rrect(13, 8, 33, 40, 6)
            c.fillStyle = white
            c.fill()
            // 5 spiral binding rings on left edge
            for (var r = 0; r < 5; r++) {
                var ry = 13.5 + r * 7.2
                rrect(8, ry - 2, 10, 4.2, 2.1)
                c.fillStyle = white
                c.fill()
                hline(12.5, 16.5, ry + 0.1, 1.8, accent)
            }
            // Microphone cutout inside notebook
            rrect(26.5, 15, 10, 16, 5)
            c.fillStyle = accent
            c.fill()
            c.strokeStyle = accent
            c.lineWidth = 2.6
            c.beginPath()
            c.arc(31.5, 26, 7.6, 0.15, Math.PI - 0.15, false)
            c.stroke()
            vbar(31.5, 34, 39.5, 2.6, accent)
            hline(26.5, 36.5, 39.5, 2.6, accent)
            break

        case "translate":
            // Rear/upper-left bubble ("A")
            rrect(6, 10, 26, 22, 5.5)
            c.fillStyle = white
            c.fill()
            c.beginPath()
            c.moveTo(11, 31)
            c.lineTo(10, 38)
            c.lineTo(18, 31)
            c.closePath()
            c.fill()
            // Front/lower-right bubble ("文") with thin teal outline separator
            rrect(22, 21, 28, 22, 5.5)
            c.fillStyle = accent
            c.fill()
            rrect(24, 23, 24, 18, 4.5)
            c.fillStyle = white
            c.fill()
            c.beginPath()
            c.moveTo(42, 40)
            c.lineTo(44, 47)
            c.lineTo(35, 40)
            c.closePath()
            c.fill()
            // Glyphs inside bubbles
            c.fillStyle = accent
            c.textAlign = "center"
            c.textBaseline = "middle"
            c.font = "bold 16px sans-serif"
            c.fillText("A", 18.5, 21.5)
            c.font = "bold 15px sans-serif"
            c.fillText("文", 36, 32.5)
            break

        case "internal":
            // Outer white ring enclosing solid white circle with coral waveform
            c.strokeStyle = white
            c.lineWidth = 3.0
            c.beginPath()
            c.arc(28, 28, 21, 0, 2 * Math.PI, false)
            c.stroke()
            dot(28, 28, 15.5, white)
            var iw = [[19, 25, 31], [23.5, 21, 35], [28, 18, 38], [32.5, 21, 35], [37, 25, 31]]
            for (var k = 0; k < iw.length; k++) {
                vbar(iw[k][0], iw[k][1], iw[k][2], 2.6, accent)
            }
            break

        default:
            c.strokeStyle = white
            c.lineWidth = 3.5
            c.beginPath()
            c.arc(28, 28, 16, 0, 2 * Math.PI, false)
            c.stroke()
        }
        c.restore()
    }
}
