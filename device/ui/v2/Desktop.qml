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
    signal quickBrightnessSet(int value)
    signal quickVolumeSet(int value)
    signal quickModeSelected(int mode)

    property alias clockText: home.clockText
    property alias modeText: home.modeText
    property alias durationText: home.durationText
    property alias dbText: home.dbText
    property alias level: home.level
    property alias angle: home.angle
    property alias recordState: home.recordState
    property alias directionAvailable: home.directionAvailable
    property alias halfRadar: home.halfRadar
    property alias idleSamplesAvailable: home.idleSamplesAvailable
    property alias statusComponent: home.statusComponent

    property string transcriptText: ""
    property string transcriptStatus: ""
    property int quickBrightness: 70
    property int quickVolume: 60
    property int quickMode: 0
    property bool quickBusy: false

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
    // Alias kept for backwards compatibility with any caller reading desktop.menuPage
    property int menuPage: page >= 2 ? (page - 2) : 0

    property string subpage: ""
    property bool powerVisible: false
    property bool quickVisible: false
    property string selectedPower: ""

    property real dragOffset: 0
    property real snapOffset: 0
    property bool moving: false

    function wrapIndex(i) {
        var n = root.totalPages
        if (n <= 0) return 0
        return ((i % n) + n) % n
    }

    function circularDelta(idx, cur, total) {
        if (total <= 1) return 0
        var d = idx - cur
        if (d > total / 2) d -= total
        if (d < -total / 2) d += total
        return d
    }

    function stepPage(delta, currentDrag) {
        if (root.totalPages <= 1 || delta === 0) {
            cancelSnap()
            return
        }
        var next = wrapIndex(root.page + delta)
        snapAnim.stop()
        root.moving = false
        // Continue smoothly from the finger's exact offset across the wrap boundary
        root.snapOffset = currentDrag + (delta > 0 ? root.width : -root.width)
        root.dragOffset = 0
        root.page = next
        snapAnim.from = root.snapOffset
        snapAnim.to = 0
        snapAnim.start()
    }

    function cancelSnap() {
        snapAnim.stop()
        root.moving = false
        root.snapOffset = root.dragOffset
        root.dragOffset = 0
        if (root.snapOffset !== 0) {
            snapAnim.from = root.snapOffset
            snapAnim.to = 0
            snapAnim.start()
        }
    }

    function beginDrag() {
        snapAnim.stop()
        root.snapOffset = 0
        root.dragOffset = 0
        root.moving = true
    }

    function updateDrag(dx) {
        if (!root.moving) return
        root.dragOffset = Math.max(-root.width, Math.min(root.width, dx))
    }

    function endDrag(dx, dy) {
        var cur = root.dragOffset
        if (Math.abs(dx) >= 48 && Math.abs(dx) > 1.2 * Math.abs(dy)) {
            // Natural drag physics: swipe left (dx < 0) advances forward; swipe right (dx > 0) goes back
            stepPage(dx < 0 ? 1 : -1, cur)
        } else {
            cancelSnap()
        }
    }

    function pageX(idx) {
        return circularDelta(idx, root.page, root.totalPages) * root.width + root.dragOffset + root.snapOffset
    }

    function pageVisible(idx) {
        var d = Math.abs(circularDelta(idx, root.page, root.totalPages))
        return d <= 1 || (root.moving && d <= 2)
    }

    function appendLevel(v) { home.appendLevel(v) }
    function confirmMark() { home.confirmMark() }
    function showPower() { quickVisible = false; selectedPower = ""; powerVisible = true }
    function showQuick() { if (!powerVisible && subpage === "") quickVisible = true }
    function hideQuick() { quickVisible = false }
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
        else if (quickVisible) quickVisible = false
        else if (subpage !== "") subpage = ""
        else page = 1
    }
    function futureName(k) { return k === "music" ? "音乐播放" : k === "translate" ? "翻译" : "内录" }
    function futureColor(k) { return k === "music" ? "#FF2D55" : k === "translate" ? "#00C7BE" : "#FF5A36" }

    onTotalPagesChanged: {
        if (page >= totalPages) page = wrapIndex(page)
    }

    NumberAnimation {
        id: snapAnim
        target: root
        property: "snapOffset"
        duration: 180
        easing.type: Easing.OutCubic
    }

    Rectangle {
        anchors.fill: parent
        color: "#000000"
    }

    // Unified dynamic N-page 360-degree circular desktop
    Item {
        id: ring
        anchors.fill: parent
        clip: true

        // Index 0: Real-time Transcription (minus-one screen to the left of Recording Home)
        Item {
            id: transcript
            width: root.width
            height: root.height
            x: root.pageX(0)
            visible: root.pageVisible(0)

            Rectangle { anchors.fill: parent; color: "#000000" }
            Text { x: 14; y: 39; text: "实时转文字"; font.pixelSize: 25; font.bold: true; color: "white" }
            Flickable {
                id: scroll
                x: 14; y: 77; width: 292; height: 191
                clip: true
                contentHeight: transcriptBody.height
                boundsBehavior: Flickable.StopAtBounds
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
            Text { x: 14; y: 274; width: 292; elide: Text.ElideRight; color: "#FF9500"; font.pixelSize: 15; text: root.transcriptStatus }

            // Horizontal swipe zones on Transcription without blocking vertical Flickable scroll
            MouseArea {
                x: 0; y: 32; width: 320; height: 44
                property real sx: 0
                property real sy: 0
                property bool horiz: false
                onPressed: { sx = mouse.x; sy = mouse.y; horiz = false; root.beginDrag() }
                onPositionChanged: {
                    if (!pressed) return
                    var dx = mouse.x - sx, dy = mouse.y - sy
                    if (!horiz && Math.abs(dx) > 8 && Math.abs(dx) >= Math.abs(dy)) horiz = true
                    if (horiz) root.updateDrag(dx)
                }
                onReleased: { root.endDrag(mouse.x - sx, mouse.y - sy); horiz = false }
                onCanceled: { root.cancelSnap(); horiz = false }
            }
            MouseArea {
                x: 0; y: 76; width: 22; height: 214
                property real sx: 0; property real sy: 0
                onPressed: { sx = mouse.x; sy = mouse.y; root.beginDrag() }
                onPositionChanged: if (pressed) root.updateDrag(mouse.x - sx)
                onReleased: root.endDrag(mouse.x - sx, mouse.y - sy)
                onCanceled: root.cancelSnap()
            }
            MouseArea {
                x: 298; y: 76; width: 22; height: 214
                property real sx: 0; property real sy: 0
                onPressed: { sx = mouse.x; sy = mouse.y; root.beginDrag() }
                onPositionChanged: if (pressed) root.updateDrag(mouse.x - sx)
                onReleased: root.endDrag(mouse.x - sx, mouse.y - sy)
                onCanceled: root.cancelSnap()
            }
        }

        // Index 1: Recording Home (default boot page; core visuals frozen)
        Item {
            id: homeWrap
            width: root.width
            height: root.height
            x: root.pageX(1)
            visible: root.pageVisible(1)

            RecorderHome {
                id: home
                anchors.fill: parent
            }

            MouseArea {
                anchors.fill: parent
                property real sx: 0
                property real sy: 0
                property bool horiz: false
                onPressed: {
                    var p = mapToItem(root, mouse.x, mouse.y)
                    sx = p.x
                    sy = p.y
                    horiz = false
                    root.beginDrag()
                }
                onPositionChanged: {
                    if (!pressed) return
                    var p = mapToItem(root, mouse.x, mouse.y)
                    var dx = p.x - sx
                    var dy = p.y - sy
                    if (!horiz && Math.abs(dx) > 8 && Math.abs(dx) >= Math.abs(dy)) horiz = true
                    if (horiz) root.updateDrag(dx)
                }
                onReleased: {
                    var p = mapToItem(root, mouse.x, mouse.y)
                    root.endDrag(p.x - sx, p.y - sy)
                    horiz = false
                }
                onCanceled: {
                    root.cancelSnap()
                    horiz = false
                }
            }
        }

        // Indices 2 .. 2 + menuPages.length - 1: Dynamic 2x2 Menu Pages
        Repeater {
            model: root.menuPages.length
            delegate: PagedMenu {
                width: root.width
                height: root.height
                x: root.pageX(2 + index)
                visible: root.pageVisible(2 + index)
                items: root.menuPages[index]
                onOpenFunction: root.openFunction(key)
                onDragStarted: root.beginDrag()
                onDragMoved: root.updateDrag(dx)
                onDragFinished: root.endDrag(dx, dy)
            }
        }
    }

    // SINGLE STATIONARY TOP STATUS BAR (never moves during horizontal swipes)
    Item {
        id: statusBar
        x: 0
        y: 0
        z: 20
        width: root.width
        height: 32
        visible: root.subpage === "" && !root.powerVisible && !root.quickVisible

        Text {
            id: statusClock
            x: 12
            y: 5
            text: root.clockText
            color: "#FFFFFF"
            font.pixelSize: 16
            font.bold: true
        }
        Loader {
            id: statusIcons
            anchors.right: parent.right
            anchors.rightMargin: 10
            y: 4
            sourceComponent: root.statusComponent
        }
    }

    // Top-edge pull-down gesture interceptor for custom QuickControls overlay
    MouseArea {
        id: topPullArea
        x: 0
        y: 0
        z: 25
        width: root.width
        height: 32
        visible: root.subpage === "" && !root.powerVisible && !root.quickVisible
        property real sx: 0
        property real sy: 0
        property bool horiz: false

        onPressed: {
            sx = mouse.x
            sy = mouse.y
            horiz = false
        }
        onPositionChanged: {
            if (!pressed) return
            var dx = mouse.x - sx
            var dy = mouse.y - sy
            if (!horiz && Math.abs(dx) > 12 && Math.abs(dx) > Math.abs(dy)) {
                horiz = true
                root.beginDrag()
            }
            if (horiz) {
                root.updateDrag(dx)
            }
        }
        onReleased: {
            var dx = mouse.x - sx
            var dy = mouse.y - sy
            if (horiz) {
                root.endDrag(dx, dy)
                horiz = false
            } else if (dy >= 34 && Math.abs(dy) > 1.2 * Math.abs(dx)) {
                root.showQuick()
            }
        }
        onCanceled: {
            if (horiz) {
                root.cancelSnap()
                horiz = false
            }
        }
    }

    // Mask any legacy per-page dot row so only the stationary dynamic indicator shows
    Rectangle {
        x: 0
        y: 298
        width: root.width
        height: 22
        z: 19
        color: "#000000"
        visible: root.subpage === "" && !root.powerVisible && !root.quickVisible
    }

    // SINGLE STATIONARY DYNAMIC BOTTOM PAGE INDICATOR (model: totalPages, never hardcoded)
    Row {
        id: pageDots
        anchors.horizontalCenter: parent.horizontalCenter
        y: 304
        z: 20
        spacing: root.totalPages > 6 ? 5 : 7
        visible: root.subpage === "" && !root.powerVisible && !root.quickVisible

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

    // Custom 3-column pull-down quick settings overlay
    QuickControls {
        id: quickPanel
        anchors.fill: parent
        z: 30
        visible: root.quickVisible
        brightness: root.quickBrightness
        volume: root.quickVolume
        currentMode: root.quickMode
        busy: root.quickBusy
        onDismiss: root.hideQuick()
        onBrightnessChangedByUser: {
            root.quickBrightness = value
            root.quickBrightnessSet(value)
        }
        onVolumeChangedByUser: {
            root.quickVolume = value
            root.quickVolumeSet(value)
        }
        onModeSelected: {
            root.quickMode = mode
            root.quickModeSelected(mode)
        }
        onOpenBrightnessSettings: {
            root.hideQuick()
            root.openNativePage("brightness")
        }
        onOpenSoundSettings: {
            root.hideQuick()
            root.openNativePage("sound")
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
