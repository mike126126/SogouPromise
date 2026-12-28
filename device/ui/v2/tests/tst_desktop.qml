import QtQuick 2.9
import QtTest 1.2
import ".." as V2

Item {
    width: 320
    height: 320

    V2.RecordingWave {
        id: wave
        width: 160
        height: 132
        visible: false
    }

    V2.Desktop {
        id: desktop
        anchors.fill: parent
        clockText: "10:28"
    }

    SignalSpy { id: nativeSpy; target: desktop; signalName: "openNativePage" }
    SignalSpy { id: quickBrightSpy; target: desktop; signalName: "quickBrightnessSet" }
    SignalSpy { id: quickVolSpy; target: desktop; signalName: "quickVolumeSet" }
    SignalSpy { id: quickModeSpy; target: desktop; signalName: "quickModeSelected" }

    TestCase {
        name: "E1UIV2"
        when: windowShown

        property var defaultMenuItems: [
            ["files", "录音文件", "#FF9500"],
            ["recordSettings", "录音设置", "#0A84FF"],
            ["music", "音乐播放", "#FF2D55"],
            ["cloud", "云同步", "#30D158"],
            ["sysSettings", "系统设置", "#636366"],
            ["memo", "语音备忘", "#AF52DE"],
            ["translate", "翻译", "#00C7BE"],
            ["internal", "内录", "#FF5A36"]
        ]

        function findById(rootItem, targetName) {
            return findChild(rootItem, targetName)
        }

        function swipe(x1, y1, x2, y2) {
            mousePress(desktop, x1, y1, Qt.LeftButton)
            mouseMove(desktop, (x1 + x2) / 2, (y1 + y2) / 2, 10, Qt.LeftButton)
            mouseMove(desktop, x2, y2, 10, Qt.LeftButton)
            mouseRelease(desktop, x2, y2, Qt.LeftButton)
            wait(220)
        }

        function init() {
            desktop.menuItems = defaultMenuItems.slice(0)
            desktop.page = 1
            desktop.subpage = ""
            desktop.powerVisible = false
            desktop.quickVisible = false
            nativeSpy.clear()
            quickBrightSpy.clear()
            quickVolSpy.clear()
            quickModeSpy.clear()
            wave.recordState = 2
            wave.reset()
            wait(20)
        }

        function test_defaultBootPageAndInventory() {
            // Default boot page is Recording Home (index 1)
            compare(desktop.page, 1)
            compare(desktop.menuPages.length, 2)
            compare(desktop.totalPages, 4)

            var keys = {}
            for (var i = 0; i < desktop.menuItems.length; i++) {
                var item = desktop.menuItems[i]
                verify(!keys[item[0]])
                keys[item[0]] = true
            }
            // Page 1 exact matrix
            compare(desktop.menuPages[0][0][0], "files")
            compare(desktop.menuPages[0][0][1], "录音文件")
            compare(desktop.menuPages[0][0][2], "#FF9500")
            compare(desktop.menuPages[0][1][0], "recordSettings")
            compare(desktop.menuPages[0][1][1], "录音设置")
            compare(desktop.menuPages[0][1][2], "#0A84FF")
            compare(desktop.menuPages[0][2][0], "music")
            compare(desktop.menuPages[0][2][1], "音乐播放")
            compare(desktop.menuPages[0][2][2], "#FF2D55")
            compare(desktop.menuPages[0][3][0], "cloud")
            compare(desktop.menuPages[0][3][1], "云同步")
            compare(desktop.menuPages[0][3][2], "#30D158")
            // Page 2 exact matrix
            compare(desktop.menuPages[1][0][0], "sysSettings")
            compare(desktop.menuPages[1][0][1], "系统设置")
            compare(desktop.menuPages[1][0][2], "#636366")
            compare(desktop.menuPages[1][1][0], "memo")
            compare(desktop.menuPages[1][1][1], "语音备忘")
            compare(desktop.menuPages[1][1][2], "#AF52DE")
            compare(desktop.menuPages[1][2][0], "translate")
            compare(desktop.menuPages[1][2][1], "翻译")
            compare(desktop.menuPages[1][2][2], "#00C7BE")
            compare(desktop.menuPages[1][3][0], "internal")
            compare(desktop.menuPages[1][3][1], "内录")
            compare(desktop.menuPages[1][3][2], "#FF5A36")
            // Scattered honeycomb shortcuts must not be top-level items
            verify(!keys.mode)
            verify(!keys.noise)
            verify(!keys.about)
        }

        function test_circularWrapForwardAndBackward() {
            // Forward (swipe right-to-left, dx < 0): 1 -> 2 -> 3 -> 0 -> 1
            compare(desktop.page, 1)
            swipe(240, 150, 80, 150)
            compare(desktop.page, 2)
            swipe(240, 150, 80, 150)
            compare(desktop.page, 3)
            swipe(240, 150, 80, 150)
            compare(desktop.page, 0)
            // Swipe left on Transcription header bar to wrap forward to Home (1)
            swipe(240, 50, 80, 50)
            compare(desktop.page, 1)

            // Backward (swipe left-to-right, dx > 0): 1 -> 0 -> 3 -> 2 -> 1
            swipe(80, 150, 240, 150)
            compare(desktop.page, 0)
            // Swipe right on Transcription header bar to wrap backward to Menu Page 2 (3)
            swipe(80, 50, 240, 50)
            compare(desktop.page, 3)
            swipe(80, 150, 240, 150)
            compare(desktop.page, 2)
            swipe(80, 150, 240, 150)
            compare(desktop.page, 1)
        }

        function test_dynamicPageCountAndWrapForFutureMenuPage() {
            // Adding a 9th menu item must dynamically create Page 3 (totalPages = 5)
            var expanded = defaultMenuItems.slice(0)
            expanded.push(["futureTool", "测试扩展", "#0A84FF"])
            desktop.menuItems = expanded
            wait(20)
            compare(desktop.menuPages.length, 3)
            compare(desktop.totalPages, 5)

            // Wrap 0 <-> 4 dynamically
            desktop.page = 0
            swipe(80, 50, 240, 50)
            compare(desktop.page, 4)
            swipe(240, 150, 80, 150)
            compare(desktop.page, 0)
        }

        function test_stationaryStatusBarAndDots() {
            // Capture statusBar & pageDots positions via child inspection
            var statusBar = null
            var pageDots = null
            var children = desktop.children
            for (var i = 0; i < children.length; i++) {
                var c = children[i]
                if (c.y === 0 && c.height === 32 && c.z === 20) statusBar = c
                if (c.y === 304 && c.z === 20) pageDots = c
            }
            verify(statusBar !== null)
            verify(pageDots !== null)
            var sx0 = statusBar.x, sy0 = statusBar.y
            var dx0 = pageDots.x, dy0 = pageDots.y
            compare(pageDots.children.length >= 4, true)

            swipe(240, 150, 80, 150) // -> page 2
            compare(statusBar.x, sx0)
            compare(statusBar.y, sy0)
            compare(pageDots.x, dx0)
            compare(pageDots.y, dy0)

            swipe(240, 150, 80, 150) // -> page 3
            compare(statusBar.x, sx0)
            compare(statusBar.y, sy0)
            compare(pageDots.x, dx0)
            compare(pageDots.y, dy0)
        }

        function test_dragOnTileDoesNotTap() {
            desktop.page = 2
            wait(20)
            // Start drag right on top of the top-left 88x88 tile (center 86, 99)
            swipe(86, 99, 250, 99)
            compare(desktop.page, 1)
            compare(nativeSpy.count, 0)
            compare(desktop.subpage, "")
        }

        function test_tileTapAndSubpageBackPreservesExactIndex() {
            // Menu Page 1 (index 2): tap top-left tile (files)
            desktop.page = 2
            wait(20)
            mouseClick(desktop, 86, 99, Qt.LeftButton)
            compare(nativeSpy.count, 1)
            compare(nativeSpy.signalArguments[0][0], "files")
            compare(desktop.page, 2)

            // Menu Page 1 (index 2): open placeholder music & back preserves index 2
            desktop.openFunction("music")
            compare(desktop.subpage, "music")
            desktop.back()
            compare(desktop.subpage, "")
            compare(desktop.page, 2)

            // Menu Page 2 (index 3): tap top-right tile (memo)
            nativeSpy.clear()
            desktop.page = 3
            wait(20)
            mouseClick(desktop, 234, 99, Qt.LeftButton)
            compare(nativeSpy.count, 1)
            compare(nativeSpy.signalArguments[0][0], "memo")
            compare(desktop.page, 3)

            // Menu Page 2 (index 3): open placeholder translate & back preserves index 3
            desktop.openFunction("translate")
            compare(desktop.subpage, "translate")
            desktop.back()
            compare(desktop.subpage, "")
            compare(desktop.page, 3)
        }

        function test_topEdgePullDownOpensQuickControls() {
            compare(desktop.quickVisible, false)
            // Swipe down from top status bar (y: 6 -> y: 120)
            mousePress(desktop, 160, 6, Qt.LeftButton)
            mouseMove(desktop, 160, 64, 10, Qt.LeftButton)
            mouseMove(desktop, 160, 120, 10, Qt.LeftButton)
            mouseRelease(desktop, 160, 120, Qt.LeftButton)
            wait(20)
            compare(desktop.quickVisible, true)
            // Dismiss via back()
            desktop.back()
            compare(desktop.quickVisible, false)
        }

        function test_wave() {
            wave.recordState = 0
            wave.appendLevel(0.4)
            wave.confirmMark()
            compare(wave.markCount, 1)
            verify(wave.samples[0].marked)
            wave.recordState = 1
            wave.appendLevel(0.8)
            compare(wave.samples.length, 1)
            wave.recordState = 0
            for (var i = 0; i < 30; i++) wave.appendLevel(0.5)
            compare(wave.samples.length, wave.capacity)
            compare(wave.markCount, 1)
            wave.recordState = 2
            compare(wave.markCount, 0)
            compare(wave.samples.length, 0)
        }
    }
}
