import QtQuick 2.9

// Single 2x2 flat iPod nano 6-style menu page hosted inside Desktop.qml's PathView.
// PathView intercepts horizontal drags at the C++ childMouseEventFilter level,
// automatically cancelling tile press states so drags never trigger accidental clicks.
Item {
    id: root
    width: 320
    height: 320
    clip: true

    property var items: []
    signal openFunction(string key)

    Rectangle {
        anchors.fill: parent
        color: "#000000"
    }

    Grid {
        x: 24
        y: 42
        columns: 2
        columnSpacing: 24
        rowSpacing: 12

        Repeater {
            model: root.items
            delegate: Item {
                width: 124
                height: 118
                scale: hitArea.pressed ? 0.94 : 1.0
                opacity: hitArea.pressed ? 0.78 : 1.0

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

                MouseArea {
                    id: hitArea
                    anchors.fill: parent
                    preventStealing: false
                    onClicked: root.openFunction(modelData[0])
                }
            }
        }
    }
}
