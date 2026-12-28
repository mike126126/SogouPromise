import QtQuick 2.9

// Custom 3-column pull-down quick settings overlay for Sogou E1 (320x320, Qt 5.9.4).
// Intercepts top-edge swipe-down so the stock OEM TopDrawerPage never appears.
// Pure QML + ES5 JS, no QtSvg, no blur/drop-shadow bloat.
Item {
    id: root
    width: 320
    height: 320
    clip: true

    signal dismiss()
    signal brightnessChangedByUser(int value)
    signal volumeChangedByUser(int value)
    signal modeSelected(int mode)
    signal openBrightnessSettings()
    signal openSoundSettings()

    property int brightness: 70
    property int volume: 60
    property int currentMode: 0
    property bool busy: false
    property var modes: [
        [0, "会议"],
        [1, "听课"],
        [2, "采访"],
        [3, "音乐"]
    ]

    function clampPercent(v) {
        return Math.max(0, Math.min(100, Math.round(v)))
    }

    Rectangle {
        anchors.fill: parent
        color: "#000000"
    }

    // Consume all background touches so nothing leaks to pages or stock drawer below.
    MouseArea {
        anchors.fill: parent
        property real sy: 0
        onPressed: sy = mouse.y
        onReleased: {
            if (sy - mouse.y >= 42) {
                root.dismiss()
            }
        }
    }

    // Top drag handle bar (tap or swipe up to dismiss)
    Item {
        id: handleBar
        x: 0
        y: 0
        width: parent.width
        height: 34

        Text {
            x: 16
            anchors.verticalCenter: parent.verticalCenter
            text: "快捷设置"
            color: "#FFFFFF"
            font.pixelSize: 16
            font.bold: true
        }

        Rectangle {
            anchors.horizontalCenter: parent.horizontalCenter
            y: 13
            width: 44
            height: 5
            radius: 2.5
            color: "#555555"
        }

        Text {
            anchors.right: parent.right
            anchors.rightMargin: 16
            anchors.verticalCenter: parent.verticalCenter
            text: "完成"
            color: "#FF9500"
            font.pixelSize: 15
        }

        MouseArea {
            anchors.fill: parent
            property real sy: 0
            onPressed: sy = mouse.y
            onReleased: {
                if (Math.abs(mouse.y - sy) < 16 || sy - mouse.y >= 18) {
                    root.dismiss()
                }
            }
        }
    }

    // 3-column layout: Column 1 = Brightness, Column 2 = Volume, Column 3 = Recording Mode
    Row {
        x: 14
        y: 42
        width: 292
        height: 224
        spacing: 12

        // Column 1: Brightness vertical drag slider
        Item {
            width: 86
            height: 224

            Rectangle {
                id: brightTrack
                anchors.horizontalCenter: parent.horizontalCenter
                y: 0
                width: 78
                height: 186
                radius: 22
                color: "#1C1C1E"
                clip: true

                Rectangle {
                    anchors.left: parent.left
                    anchors.right: parent.right
                    anchors.bottom: parent.bottom
                    height: Math.round(parent.height * root.clampPercent(root.brightness) / 100)
                    color: "#FFD60A"
                }

                // Minimalist sun icon
                Canvas {
                    anchors.horizontalCenter: parent.horizontalCenter
                    anchors.bottom: parent.bottom
                    anchors.bottomMargin: 14
                    width: 26
                    height: 26
                    property color ink: root.brightness > 22 ? "#000000" : "#FFFFFF"
                    onInkChanged: requestPaint()
                    onPaint: {
                        var c = getContext("2d")
                        c.clearRect(0, 0, width, height)
                        c.strokeStyle = ink
                        c.fillStyle = ink
                        c.lineWidth = 2.0
                        c.lineCap = "round"
                        c.beginPath()
                        c.arc(13, 13, 4.5, 0, 2 * Math.PI, false)
                        c.fill()
                        for (var i = 0; i < 8; i++) {
                            var a = i * Math.PI / 4
                            c.beginPath()
                            c.moveTo(13 + 7.2 * Math.cos(a), 13 + 7.2 * Math.sin(a))
                            c.lineTo(13 + 10.5 * Math.cos(a), 13 + 10.5 * Math.sin(a))
                            c.stroke()
                        }
                    }
                }

                Text {
                    anchors.horizontalCenter: parent.horizontalCenter
                    y: 12
                    text: root.clampPercent(root.brightness) + "%"
                    color: root.brightness > 82 ? "#000000" : "#FFFFFF"
                    font.pixelSize: 15
                    font.bold: true
                }

                MouseArea {
                    anchors.fill: parent
                    function applyY(yPos) {
                        var pct = root.clampPercent((1 - (yPos / height)) * 100)
                        if (pct !== root.brightness) {
                            root.brightness = pct
                            root.brightnessChangedByUser(pct)
                        }
                    }
                    onPressed: applyY(mouse.y)
                    onPositionChanged: if (pressed) applyY(mouse.y)
                }
            }

            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                y: 194
                text: "亮度"
                color: "#FFFFFF"
                font.pixelSize: 16
                MouseArea {
                    anchors.fill: parent
                    anchors.margins: -6
                    onClicked: root.openBrightnessSettings()
                }
            }
        }

        // Column 2: Volume vertical drag slider
        Item {
            width: 86
            height: 224

            Rectangle {
                id: volTrack
                anchors.horizontalCenter: parent.horizontalCenter
                y: 0
                width: 78
                height: 186
                radius: 22
                color: "#1C1C1E"
                clip: true

                Rectangle {
                    anchors.left: parent.left
                    anchors.right: parent.right
                    anchors.bottom: parent.bottom
                    height: Math.round(parent.height * root.clampPercent(root.volume) / 100)
                    color: "#0A84FF"
                }

                // Minimalist speaker icon
                Canvas {
                    anchors.horizontalCenter: parent.horizontalCenter
                    anchors.bottom: parent.bottom
                    anchors.bottomMargin: 14
                    width: 26
                    height: 26
                    property color ink: root.volume > 22 ? "#000000" : "#FFFFFF"
                    onInkChanged: requestPaint()
                    onPaint: {
                        var c = getContext("2d")
                        c.clearRect(0, 0, width, height)
                        c.fillStyle = ink
                        c.strokeStyle = ink
                        c.lineWidth = 2.0
                        c.lineCap = "round"
                        c.lineJoin = "round"
                        c.beginPath()
                        c.moveTo(4, 10)
                        c.lineTo(8, 10)
                        c.lineTo(14, 5)
                        c.lineTo(14, 21)
                        c.lineTo(8, 16)
                        c.lineTo(4, 16)
                        c.closePath()
                        c.fill()
                        c.beginPath()
                        c.arc(14, 13, 5, -0.75, 0.75, false)
                        c.stroke()
                        c.beginPath()
                        c.arc(14, 13, 9, -0.75, 0.75, false)
                        c.stroke()
                    }
                }

                Text {
                    anchors.horizontalCenter: parent.horizontalCenter
                    y: 12
                    text: root.clampPercent(root.volume) + "%"
                    color: root.volume > 82 ? "#000000" : "#FFFFFF"
                    font.pixelSize: 15
                    font.bold: true
                }

                MouseArea {
                    anchors.fill: parent
                    function applyY(yPos) {
                        var pct = root.clampPercent((1 - (yPos / height)) * 100)
                        if (pct !== root.volume) {
                            root.volume = pct
                            root.volumeChangedByUser(pct)
                        }
                    }
                    onPressed: applyY(mouse.y)
                    onPositionChanged: if (pressed) applyY(mouse.y)
                }
            }

            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                y: 194
                text: "音量"
                color: "#FFFFFF"
                font.pixelSize: 16
                MouseArea {
                    anchors.fill: parent
                    anchors.margins: -6
                    onClicked: root.openSoundSettings()
                }
            }
        }

        // Column 3: Recording mode selector
        Item {
            width: 96
            height: 224

            Column {
                width: parent.width
                spacing: 8

                Repeater {
                    model: root.modes
                    delegate: Rectangle {
                        width: 96
                        height: 40.5
                        radius: 14
                        property bool active: root.currentMode === modelData[0]
                        color: active ? "#FF9500" : "#1C1C1E"
                        opacity: modeHit.pressed ? 0.75 : (root.busy && !active ? 0.45 : 1.0)

                        Text {
                            anchors.centerIn: parent
                            text: modelData[1]
                            color: parent.active ? "#000000" : "#FFFFFF"
                            font.pixelSize: 16
                            font.bold: parent.active
                        }

                        MouseArea {
                            id: modeHit
                            anchors.fill: parent
                            onClicked: {
                                if (!root.busy) {
                                    root.currentMode = modelData[0]
                                    root.modeSelected(modelData[0])
                                }
                            }
                        }
                    }
                }
            }

            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                y: 194
                text: root.busy ? "录音中" : "录音模式"
                color: root.busy ? "#FF9500" : "#FFFFFF"
                font.pixelSize: 16
            }
        }
    }

    // Bottom dismiss hint bar
    Rectangle {
        anchors.horizontalCenter: parent.horizontalCenter
        y: 276
        width: 120
        height: 32
        radius: 16
        color: "#1C1C1E"
        Text {
            anchors.centerIn: parent
            text: "向上收起"
            color: "#A1A1A6"
            font.pixelSize: 14
        }
        MouseArea {
            anchors.fill: parent
            onClicked: root.dismiss()
        }
    }
}
