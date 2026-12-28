import QtQuick 2.9

Item {
    id: root
    width: 320
    height: 320
    clip: true

    // Host adapter: all OEM actions stay outside this visual component.
    signal openNativePage(string key)
    signal powerRequested(string action)
    signal closePower()
    signal levelAppended(real v)
    signal markConfirmed()

    property string clockText: ""
    property string modeText: ""
    property string durationText: "00:00:00"
    property string dbText: "— dB"
    property real level: 0
    property real angle: 0
    property int recordState: 2
    property bool directionAvailable: false
    property bool halfRadar: false
    property bool idleSamplesAvailable: false
    property Component statusComponent

    property string transcriptText: ""
    property string transcriptStatus: ""

    // Single data-driven menu source: automatically chunked into 2x2 pages (max 4 items/page).
    // Adding a 9th+ item automatically appends a new desktop page and bottom dot.
    property var menuItems: [
        ["files", "录音文件", "#FF9500"],
        ["recordSettings", "录音设置", "#0A84FF"],
        ["music", "音乐播放", "#FF2D55"],
        ["cloud", "云同步", "#30D158"],
        ["sysSettings", "系统设置", "#636366"],
        ["memo", "语音备忘", "#AF52DE"],
        ["translate", "翻译", "#00C7BE"],
        ["internal", "内录", "#FF5A36"]
    ]

    function buildMenuPages(items) {
        var out = []
        if (!items || !items.length) return out
        for (var i = 0; i < items.length; i += 4) {
            out.push(items.slice(i, i + 4))
        }
        return out
    }

    property var menuPages: buildMenuPages(menuItems)
    // Dynamic ring order: 0=Transcription, 1=Recording Home (default), 2..N-1=Menu Pages
    property int totalPages: 2 + menuPages.length
    property int page: 1
    property int menuPage: page >= 2 ? (page - 2) : 0
    property bool _syncingPage: false

    property string subpage: ""
    property bool powerVisible: false
    property string selectedPower: ""
    property real _dragStartOffset: 0
    property int _dragStartIndex: 1

    function wrapIndex(i) {
        var n = root.totalPages
        if (n <= 0) return 0
        return ((i % n) + n) % n
    }

    function offsetDelta(startOff, endOff, total) {
        if (total <= 0) return 0
        var d = endOff - startOff
        while (d > total / 2) d -= total
        while (d < -total / 2) d += total
        return d
    }

    onPageChanged: {
        if (_syncingPage) return
        var wrapped = wrapIndex(page)
        if (wrapped !== page) {
            page = wrapped
            return
        }
        if (pager.currentIndex !== wrapped) {
            _syncingPage = true
            pager.positionViewAtIndex(wrapped, PathView.Center)
            pager.currentIndex = wrapped
            _syncingPage = false
        }
    }

    onTotalPagesChanged: {
        if (page >= totalPages) page = wrapIndex(page)
        pager.positionViewAtIndex(page, PathView.Center)
    }

    function appendLevel(v) { root.levelAppended(v) }
    function confirmMark() { root.markConfirmed() }
    function showPower() { selectedPower = ""; powerVisible = true }
    function openFunction(key) {
        if (key === "music" || key === "translate" || key === "internal" || key === "recordSettings" || key === "cloud") {
            subpage = key
        } else {
            openNativePage(key)
        }
    }
    function dismissPower() { powerVisible = false; selectedPower = ""; closePower() }
    function back() {
        if (powerVisible) dismissPower()
        else if (subpage !== "") subpage = ""
        else page = 1
    }
    function futureName(k) { return k === "music" ? "音乐播放" : k === "translate" ? "翻译" : "内录" }
    function futureColor(k) { return k === "music" ? "#FF2D55" : k === "translate" ? "#00C7BE" : "#FF5A36" }

    Rectangle {
        anchors.fill: parent
        color: "#000000"
    }

    // Native Qt Quick PathView: C++ childMouseEventFilter intercepts horizontal drags
    // even when starting on menu tile MouseAreas or inside the Transcription Flickable.
    PathView {
        id: pager
        anchors.fill: parent
        model: root.totalPages
        interactive: root.subpage === "" && !root.powerVisible
        snapMode: PathView.SnapOneItem
        highlightRangeMode: PathView.StrictlyEnforceRange
        preferredHighlightBegin: 0.5
        preferredHighlightEnd: 0.5
        highlightMoveDuration: 180
        flickDeceleration: 900
        maximumFlickVelocity: 3200
        dragMargin: root.width
        cacheItemCount: Math.max(4, root.totalPages)
        pathItemCount: Math.min(3, root.totalPages)
        clip: true

        path: Path {
            startX: -root.width
            startY: root.height * 0.5
            PathLine {
                x: root.width * 2
                y: root.height * 0.5
            }
        }

        Component.onCompleted: {
            root._syncingPage = true
            pager.currentIndex = root.page
            pager.positionViewAtIndex(root.page, PathView.Center)
            root._syncingPage = false
        }

        property bool _gestureActive: false

        onDragStarted: {
            root._dragStartIndex = pager.currentIndex
            root._dragStartOffset = pager.offset
            pager._gestureActive = true
        }

        onDragEnded: {
            if (root.totalPages <= 1) return
            var d = root.offsetDelta(root._dragStartOffset, pager.offset, root.totalPages)
            // Only assist slow short drags where PathView is NOT already flicking
            // and would otherwise snap back to _dragStartIndex.
            if (!pager.flicking && pager.currentIndex === root._dragStartIndex && Math.abs(d) >= 0.20 && Math.abs(d) < 0.50) {
                var step = d < 0 ? 1 : -1
                pager.currentIndex = root.wrapIndex(root._dragStartIndex + step)
            }
        }

        onMovementEnded: {
            pager._gestureActive = false
        }

        onCurrentIndexChanged: {
            if (!root._syncingPage && currentIndex >= 0 && currentIndex < root.totalPages) {
                if (pager._gestureActive && root.totalPages > 2) {
                    var delta = root.offsetDelta(root._dragStartIndex, currentIndex, root.totalPages)
                    if (Math.abs(delta) > 1) {
                        root._syncingPage = true
                        var clamped = root.wrapIndex(root._dragStartIndex + (delta > 0 ? 1 : -1))
                        pager.currentIndex = clamped
                        root.page = clamped
                        root._syncingPage = false
                        return
                    }
                }
                root._syncingPage = true
                root.page = currentIndex
                root._syncingPage = false
            }
        }

        delegate: Item {
            width: root.width
            height: root.height
            property int pageIdx: index

            Loader {
                anchors.fill: parent
                sourceComponent: pageIdx === 0 ? transcriptComp : (pageIdx === 1 ? homeComp : menuComp)
                onLoaded: {
                    if (pageIdx >= 2 && item) {
                        item.items = Qt.binding(function() {
                            return root.menuPages[pageIdx - 2] || []
                        })
                    }
                }
            }
        }
    }

    // Index 0: Real-time Transcription (vertical scroll preserved; horizontal drags stolen natively by PathView)
    Component {
        id: transcriptComp
        Item {
            width: root.width
            height: root.height
            Rectangle { anchors.fill: parent; color: "#000000" }
            Text {
                x: 14
                y: 39
                text: "实时转文字"
                font.pixelSize: 25
                font.bold: true
                color: "white"
            }
            Flickable {
                id: scroll
                x: 14
                y: 77
                width: 292
                height: 191
                clip: true
                contentHeight: transcriptBody.height
                interactive: transcriptBody.height > scroll.height
                pressDelay: 0
                boundsBehavior: Flickable.StopAtBounds
                flickableDirection: Flickable.VerticalFlick
                property bool follow: true
                onMovementStarted: follow = false
                onMovementEnded: if (atYEnd) follow = true
                Text {
                    id: transcriptBody
                    width: scroll.width
                    wrapMode: Text.Wrap
                    lineHeight: 1.25
                    font.pixelSize: 22
                    color: "#F5F5F7"
                    text: root.transcriptText.length ? root.transcriptText : (root.recordState === 2 ? "开始录音后，显示实时转写内容" : "")
                    onHeightChanged: if (scroll.follow) scroll.contentY = Math.max(0, height - scroll.height)
                }
            }
            Text {
                x: 14
                y: 274
                width: 292
                elide: Text.ElideRight
                color: "#FF9500"
                font.pixelSize: 15
                text: root.transcriptStatus
            }
        }
    }

    // Index 1: Recording Home (header hidden; lifted into single stationary statusBar below)
    Component {
        id: homeComp
        RecorderHome {
            showHeader: false
            clockText: root.clockText
            modeText: root.modeText
            durationText: root.durationText
            dbText: root.dbText
            level: root.level
            angle: root.angle
            recordState: root.recordState
            directionAvailable: root.directionAvailable
            halfRadar: root.halfRadar
            idleSamplesAvailable: root.idleSamplesAvailable
            statusComponent: root.statusComponent

            Connections {
                target: root
                onLevelAppended: appendLevel(v)
                onMarkConfirmed: confirmMark()
            }
        }
    }

    // Indices 2+: Dynamic 2x2 Menu Pages
    Component {
        id: menuComp
        PagedMenu {
            onOpenFunction: root.openFunction(key)
        }
    }

    // SINGLE STATIONARY TOP STATUS BAR (exact lift of RecorderHome header: time + live mode pill + icons)
    Rectangle {
        id: statusBar
        x: 0
        y: 0
        z: 20
        width: root.width
        height: 32
        color: "#000000"
        visible: root.subpage === "" && !root.powerVisible

        Text {
            id: statusClock
            x: 12
            y: 5
            text: root.clockText
            color: "#FFFFFF"
            font.pixelSize: 16
            font.bold: true
        }
        Rectangle {
            id: modePill
            x: statusClock.x + statusClock.implicitWidth + 6
            y: 5
            height: 24
            radius: 12
            color: "#242426"
            width: Math.max(0, Math.min(modeLabel.implicitWidth + 16, statusIcons.x - x - 6))
            visible: root.modeText.length > 0 && width > 8

            Text {
                id: modeLabel
                anchors.centerIn: parent
                width: Math.max(0, parent.width - 12)
                elide: Text.ElideRight
                text: root.modeText
                color: "#FF9500"
                font.pixelSize: 14
                horizontalAlignment: Text.AlignHCenter
            }
        }
        Loader {
            id: statusIcons
            anchors.right: parent.right
            anchors.rightMargin: 10
            y: 4
            sourceComponent: root.statusComponent
        }
    }

    // Mask legacy 3-dot row inside frozen RecorderHome so only dynamic pageDots show
    Rectangle {
        x: 0
        y: 298
        width: root.width
        height: 22
        z: 19
        color: "#000000"
        visible: root.subpage === "" && !root.powerVisible
    }

    // SINGLE STATIONARY DYNAMIC BOTTOM PAGE INDICATOR (model: totalPages, never hardcoded)
    Row {
        id: pageDots
        anchors.horizontalCenter: parent.horizontalCenter
        y: 304
        z: 20
        spacing: root.totalPages > 6 ? 5 : 7
        visible: root.subpage === "" && !root.powerVisible

        Repeater {
            id: dotsRepeater
            model: root.totalPages
            Rectangle {
                width: 6
                height: 6
                radius: 3
                color: index === root.page ? "#FFFFFF" : "#555555"
            }
        }
    }

    // Subpage hubs & unified placeholders (preserving exact desktop ring index on back)
    Rectangle {
        anchors.fill: parent
        z: 35
        color: "#000000"
        visible: root.subpage !== ""

        MouseArea {
            anchors.fill: parent
            property real sx: 0
            property real sy: 0
            onPressed: { sx = mouse.x; sy = mouse.y }
            onReleased: if (sx <= 28 && mouse.x - sx >= 44 && Math.abs(mouse.x - sx) > 1.3 * Math.abs(mouse.y - sy)) root.subpage = ""
        }
        Text {
            x: 16; y: 9
            text: "‹"
            font.pixelSize: 32
            color: "#FF9500"
            MouseArea { anchors.fill: parent; anchors.margins: -8; onClicked: root.subpage = "" }
        }
        Item {
            anchors.fill: parent
            visible: root.subpage === "recordSettings"
            Text { x: 40; y: 12; text: "录音设置"; font.pixelSize: 26; font.bold: true; color: "white" }
            Repeater {
                model: [["录音模式", "mode"], ["降噪方式", "noise"], ["其他录音设置", "recordSettings"]]
                delegate: Rectangle {
                    x: 14; y: 64 + index * 78; width: 292; height: 64; radius: 18; color: "#1C1C1E"
                    Text { x: 20; anchors.verticalCenter: parent.verticalCenter; text: modelData[0]; color: "white"; font.pixelSize: 22 }
                    Text { anchors.right: parent.right; anchors.rightMargin: 18; anchors.verticalCenter: parent.verticalCenter; text: "›"; font.pixelSize: 26; color: "#888" }
                    MouseArea { anchors.fill: parent; onClicked: root.openNativePage(modelData[1]) }
                }
            }
        }
        Item {
            anchors.fill: parent
            visible: root.subpage === "cloud"
            Text { x: 40; y: 12; text: "云同步"; font.pixelSize: 26; font.bold: true; color: "white" }
            Repeater {
                model: [["同步状态", "sync"], ["绑定 APP", "binding"], ["上传队列", "queue"]]
                delegate: Rectangle {
                    x: 14; y: 64 + index * 78; width: 292; height: 64; radius: 18; color: "#1C1C1E"
                    Text { x: 20; anchors.verticalCenter: parent.verticalCenter; text: modelData[0]; color: "white"; font.pixelSize: 22 }
                    Text { anchors.right: parent.right; anchors.rightMargin: 18; anchors.verticalCenter: parent.verticalCenter; text: "›"; font.pixelSize: 26; color: "#888" }
                    MouseArea { anchors.fill: parent; onClicked: root.openNativePage(modelData[1]) }
                }
            }
        }
        Item {
            anchors.fill: parent
            visible: root.subpage === "music" || root.subpage === "translate" || root.subpage === "internal"
            Rectangle {
                anchors.horizontalCenter: parent.horizontalCenter
                y: 68; width: 88; height: 88; radius: 20
                color: root.futureColor(root.subpage)
                MenuGlyph {
                    anchors.centerIn: parent
                    width: 58; height: 58
                    kind: root.subpage
                    accentColor: root.futureColor(root.subpage)
                }
            }
            Text { anchors.horizontalCenter: parent.horizontalCenter; y: 178; text: root.futureName(root.subpage); font.pixelSize: 26; font.bold: true; color: "white" }
            Text { anchors.horizontalCenter: parent.horizontalCenter; y: 226; text: "正在研发中，敬请期待"; font.pixelSize: 19; color: "#A1A1A6"; horizontalAlignment: Text.AlignHCenter }
        }
    }

    // Power overlay (unchanged behavior)
    Rectangle {
        anchors.fill: parent
        z: 40
        color: "#000000"
        visible: root.powerVisible
        MouseArea { anchors.fill: parent }
        Rectangle {
            x: 12; y: 12; width: 296; height: 37; radius: 18; color: "#1C1C1E"
            Text { anchors.centerIn: parent; text: "取消"; color: "#DDD"; font.pixelSize: 18 }
            MouseArea { anchors.fill: parent; onClicked: root.dismissPower() }
        }
        Repeater {
            model: [["关机", "shutdown", "#FF453A"], ["重启", "reboot", "#303033"]]
            delegate: Item {
                x: 20 + index * 148; y: 83; width: 132; height: 190
                Rectangle {
                    anchors.horizontalCenter: parent.horizontalCenter
                    width: 110; height: 110; radius: 55; color: modelData[2]
                    Canvas {
                        anchors.centerIn: parent; width: 64; height: 64
                        onPaint: {
                            var c = getContext("2d"); c.clearRect(0, 0, width, height); c.strokeStyle = "#FFF"; c.lineWidth = 6; c.lineCap = "round"
                            c.beginPath()
                            if (index === 0) { c.moveTo(32, 5); c.lineTo(32, 32); c.stroke(); c.beginPath(); c.arc(32, 32, 24, -0.95, 4.09, false); c.stroke() }
                            else { c.arc(32, 32, 24, -0.7, Math.PI * 1.75, false); c.stroke(); c.beginPath(); c.moveTo(49, 6); c.lineTo(49, 21); c.lineTo(34, 21); c.stroke() }
                        }
                    }
                }
                Text { anchors.horizontalCenter: parent.horizontalCenter; y: 129; text: modelData[0]; font.pixelSize: 26; color: "white" }
                MouseArea { anchors.fill: parent; onClicked: { if (root.recordState === 2) root.powerRequested(modelData[1]); else root.selectedPower = modelData[1] } }
            }
        }
        Rectangle {
            anchors.fill: parent; color: "#000000"; visible: root.selectedPower !== ""
            MouseArea { anchors.fill: parent }
            Text { x: 18; y: 55; width: 284; wrapMode: Text.Wrap; color: "white"; font.pixelSize: 24; text: "当前录音尚未结束。\n请先完整保存录音。" }
            Text { x: 18; y: 146; width: 284; wrapMode: Text.Wrap; color: "#AAA"; font.pixelSize: 18; text: "确认后由原厂录音流程保存，保存成功后才执行" + (root.selectedPower === "shutdown" ? "关机。" : "重启。") }
            Rectangle { x: 14; y: 224; width: 140; height: 62; radius: 20; color: "#303033"; Text { anchors.centerIn: parent; color: "white"; font.pixelSize: 21; text: "取消" } MouseArea { anchors.fill: parent; onClicked: root.selectedPower = "" } }
            Rectangle { x: 166; y: 224; width: 140; height: 62; radius: 20; color: "#FF453A"; Text { anchors.centerIn: parent; color: "white"; font.pixelSize: 21; text: "保存并继续" } MouseArea { anchors.fill: parent; onClicked: root.powerRequested(root.selectedPower) } }
        }
    }
}
