import QtQuick 2.9

// Single 2x2 flat iPod nano 6-style menu page for the unified 360-degree circular desktop.
// Status bar and bottom page dots live stationary on Desktop.qml (never duplicated here).
// Pure QML + ES5 JS, Qt 5.9.4 compatible.
Item {
    id: root
    width: 320
    height: 320
    clip: true

    property var items: []
    property int pressedIndex: -1

    signal openFunction(string key)
    signal dragStarted()
    signal dragMoved(real dx)
    signal dragFinished(real dx, real dy)

    function hitIndex(px, py) {
        var gx = 24
        var gy = 40
        var cellW = 124
        var cellH = 118
        var colGap = 24
        var rowGap = 12
        var relX = px - gx
        var relY = py - gy
        if (relX < 0 || relY < 0) return -1
        var col = Math.floor(relX / (cellW + colGap))
        var row = Math.floor(relY / (cellH + rowGap))
        if (col < 0 || col > 1 || row < 0 || row > 1) return -1
        var inCol = relX - col * (cellW + colGap)
        var inRow = relY - row * (cellH + rowGap)
        if (inCol > cellW || inRow > cellH) return -1
        var idx = row * 2 + col
        return (items && idx < items.length) ? idx : -1
    }

    Rectangle {
        anchors.fill: parent
        color: "#000000"
    }

    Grid {
        x: 24
        y: 40
        columns: 2
        columnSpacing: 24
        rowSpacing: 12

        Repeater {
            model: root.items
            delegate: Item {
                width: 124
                height: 118
                scale: root.pressedIndex === index ? 0.94 : 1.0
                opacity: root.pressedIndex === index ? 0.78 : 1.0

                Rectangle {
                    id: tile
                    anchors.horizontalCenter: parent.horizontalCenter
                    y: 0
                    width: 88
                    height: 88
                    radius: 20
                    color: modelData[2]

                    MenuGlyph {
                        anchors.centerIn: parent
                        width: 58
                        height: 58
                        kind: modelData[0]
                        accentColor: modelData[2]
                    }
                }

                Text {
                    anchors.horizontalCenter: parent.horizontalCenter
                    y: tile.height + 7
                    width: 124
                    text: modelData[1]
                    color: "#FFFFFF"
                    font.pixelSize: 18
                    horizontalAlignment: Text.AlignHCenter
                    elide: Text.ElideNone
                }
            }
        }
    }

    // Unified touch area: taps launch the tile; horizontal drags drive the circular desktop
    // without ever firing an accidental icon click.
    MouseArea {
        anchors.fill: parent
        property real sx: 0
        property real sy: 0
        property bool horizontalDrag: false

        onPressed: {
            sx = mouse.x
            sy = mouse.y
            horizontalDrag = false
            root.pressedIndex = root.hitIndex(mouse.x, mouse.y)
            root.dragStarted()
        }
        onPositionChanged: {
            if (!pressed) return
            var dx = mouse.x - sx
            var dy = mouse.y - sy
            if (Math.abs(dx) > 10 || Math.abs(dy) > 10) {
                root.pressedIndex = -1
            }
            if (!horizontalDrag && Math.abs(dx) > 8 && Math.abs(dx) >= Math.abs(dy)) {
                horizontalDrag = true
            }
            if (horizontalDrag) {
                root.dragMoved(dx)
            }
        }
        onReleased: {
            var dx = mouse.x - sx
            var dy = mouse.y - sy
            var tapIdx = root.pressedIndex
            root.pressedIndex = -1
            if (horizontalDrag) {
                horizontalDrag = false
                root.dragFinished(dx, dy)
            } else {
                root.dragFinished(0, 0)
                if (tapIdx >= 0 && root.items && tapIdx < root.items.length && Math.abs(dx) <= 10 && Math.abs(dy) <= 10) {
                    root.openFunction(root.items[tapIdx][0])
                }
            }
        }
        onCanceled: {
            root.pressedIndex = -1
            horizontalDrag = false
            root.dragFinished(0, 0)
        }
    }
}
