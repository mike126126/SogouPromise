import QtQuick 2.9

// iPod nano 6-style 2x2 paged launcher for Sogou E1 (320x320, Qt 5.9.4).
// Pure black background, flat high-contrast tiles, lightweight ListView paging.
Item {
    id: root
    width: 320
    height: 320
    clip: true

    signal openFunction(string key)
    signal returnHome()

    property string clockText: ""
    property Component statusComponent
    property int currentPage: 0

    // Exact 8-item matrix: [key, label, tileColor]
    property var pages: [
        [
            ["files", "录音文件", "#FF9500"],
            ["recordSettings", "录音设置", "#0A84FF"],
            ["music", "音乐播放", "#FF2D55"],
            ["cloud", "云同步", "#30D158"]
        ],
        [
            ["sysSettings", "系统设置", "#636366"],
            ["memo", "语音备忘", "#AF52DE"],
            ["translate", "翻译", "#00C7BE"],
            ["internal", "内录", "#FF5A36"]
        ]
    ]

    function goToPage(index) {
        var clamped = Math.max(0, Math.min(pages.length - 1, index))
        pager.positionViewAtIndex(clamped, ListView.SnapPosition)
        currentPage = clamped
    }

    Rectangle {
        anchors.fill: parent
        color: "#000000"
    }

    // Top status bar: matches RecorderHome.qml layout without overlapping the 2x2 grid
    Text {
        id: clock
        x: 12
        y: 5
        z: 2
        text: root.clockText
        color: "#FFFFFF"
        font.pixelSize: 16
        font.bold: true
    }
    Loader {
        id: status
        anchors.right: parent.right
        anchors.rightMargin: 10
        y: 4
        z: 2
        sourceComponent: root.statusComponent
    }

    // Horizontal 2-page container (Page 1: Core, Page 2: System & Extensions)
    ListView {
        id: pager
        anchors.fill: parent
        orientation: ListView.Horizontal
        snapMode: ListView.SnapOneItem
        highlightRangeMode: ListView.StrictlyEnforceRange
        highlightMoveDuration: 180
        boundsBehavior: Flickable.DragAndOvershootBounds
        flickDeceleration: 2400
        maximumFlickVelocity: 1600
        clip: true
        model: root.pages
        onCurrentIndexChanged: root.currentPage = currentIndex
        onDragEnded: {
            if (currentIndex === 0 && contentX < -42) {
                root.returnHome()
            }
        }

        delegate: Item {
            width: pager.width
            height: pager.height

            Grid {
                x: 24
                y: 40
                columns: 2
                columnSpacing: 24
                rowSpacing: 12

                Repeater {
                    model: modelData
                    delegate: Item {
                        width: 124
                        height: 118

                        Item {
                            id: tileWrap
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
                        }

                        MouseArea {
                            id: hitArea
                            anchors.fill: parent
                            onClicked: root.openFunction(modelData[0])
                        }
                    }
                }
            }
        }
    }

    // Narrow left-edge swipe-right zone to return to Recording Home when on Page 1
    MouseArea {
        x: 0
        y: 32
        width: 18
        height: parent.height - 64
        z: 3
        enabled: root.currentPage === 0
        property real sx: 0
        property real sy: 0
        onPressed: {
            sx = mouse.x
            sy = mouse.y
        }
        onReleased: {
            var dx = mouse.x - sx
            var dy = mouse.y - sy
            if (dx >= 40 && Math.abs(dx) > 1.3 * Math.abs(dy)) {
                root.returnHome()
            }
        }
    }

    // Bottom 2-dot pagination indicator
    Row {
        anchors.horizontalCenter: parent.horizontalCenter
        y: 302
        z: 2
        spacing: 8
        Repeater {
            model: root.pages.length
            Rectangle {
                width: 6
                height: 6
                radius: 3
                color: index === root.currentPage ? "#FFFFFF" : "#555555"
            }
        }
    }
}
