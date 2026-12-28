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
        modeText: "会议模式"
    }

    SignalSpy { id: nativeSpy; target: desktop; signalName: "openNativePage" }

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

        function swipe(x1, y1, x2, y2) {
            mousePress(desktop, x1, y1, Qt.LeftButton)
            mouseMove(desktop, x1 + (x2 - x1) * 0.35, y1 + (y2 - y1) * 0.35, 16, Qt.LeftButton)
            mouseMove(desktop, x1 + (x2 - x1) * 0.7, y1 + (y2 - y1) * 0.7, 16, Qt.LeftButton)
            mouseMove(desktop, x2, y2, 16, Qt.LeftButton)
            mouseRelease(desktop, x2, y2, Qt.LeftButton)
            wait(280)
        }

        function init() {
            desktop.menuItems = defaultMenuItems.slice(0)
            desktop.modeText = "会议模式"
            desktop.page = 1
            desktop.subpage = ""
            desktop.powerVisible = false
            nativeSpy.clear()
            wave.recordState = 2
            wave.reset()
            wait(60)
        }

        function test_defaultBootPageAndInventory() {
            compare(desktop.page, 1)
            compare(desktop.menuPages.length, 2)
            compare(desktop.totalPages, 4)

            var keys = {}
            for (var i = 0; i < desktop.menuItems.length; i++) {
                var item = desktop.menuItems[i]
                verify(!keys[item[0]])
                keys[item[0]] = true
            }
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
            verify(!keys.mode)
            verify(!keys.noise)
            verify(!keys.about)
        }

        function test_circularWrapForwardAndBackward() {
            // Forward (swipe right-to-left, dx < 0): 1 -> 2 -> 3 -> 0 -> 1
            compare(desktop.page, 1)
            swipe(240, 160, 70, 160)
            compare(desktop.page, 2)
            swipe(240, 160, 70, 160)
            compare(desktop.page, 3)
            swipe(240, 160, 70, 160)
            compare(desktop.page, 0)
            // Swipe left starting DIRECTLY inside the Transcription Flickable text area
            swipe(240, 160, 70, 160)
            compare(desktop.page, 1)

            // Backward (swipe left-to-right, dx > 0): 1 -> 0 -> 3 -> 2 -> 1
            swipe(70, 160, 240, 160)
            compare(desktop.page, 0)
            // Swipe right starting DIRECTLY inside the Transcription Flickable text area
            swipe(70, 160, 240, 160)
            compare(desktop.page, 3)
            swipe(70, 160, 240, 160)
            compare(desktop.page, 2)
            swipe(70, 160, 240, 160)
            compare(desktop.page, 1)
        }

        function test_shortFastFlickMenu1ToMenu2() {
            desktop.page = 2
            wait(60)
            // Fast short thumb flick (~90px over 32ms) must commit Menu 1 -> Menu 2
            mousePress(desktop, 200, 160, Qt.LeftButton)
            mouseMove(desktop, 155, 160, 16, Qt.LeftButton)
            mouseMove(desktop, 110, 160, 16, Qt.LeftButton)
            mouseRelease(desktop, 110, 160, Qt.LeftButton)
            wait(320)
            compare(desktop.page, 3)

            // Moderate short non-flick drag (~85px over 200ms) must also commit Menu 2 -> Transcription (0)
            mousePress(desktop, 205, 160, Qt.LeftButton)
            mouseMove(desktop, 175, 160, 60, Qt.LeftButton)
            mouseMove(desktop, 145, 160, 70, Qt.LeftButton)
            mouseMove(desktop, 120, 160, 70, Qt.LeftButton)
            mouseRelease(desktop, 120, 160, Qt.LeftButton)
            wait(320)
            compare(desktop.page, 0)
        }

        function test_fastFlickAdvancesExactlyOnePage() {
            // Fast flicks (90-105px in 60-80ms) must ALWAYS change page by EXACTLY 1, never 2.
            function fastFlick(x1, x2) {
                mousePress(desktop, x1, 160, Qt.LeftButton)
                mouseMove(desktop, x1 + (x2 - x1) * 0.35, 160, 20, Qt.LeftButton)
                mouseMove(desktop, x1 + (x2 - x1) * 0.7, 160, 20, Qt.LeftButton)
                mouseMove(desktop, x2, 160, 25, Qt.LeftButton)
                mouseRelease(desktop, x2, 160, Qt.LeftButton)
                wait(400)
            }

            // Menu 1 (2) forward -> 3, backward -> 1
            desktop.page = 2; wait(60)
            fastFlick(210, 110)
            compare(desktop.page, 3)

            desktop.page = 2; wait(60)
            fastFlick(110, 210)
            compare(desktop.page, 1)

            // Home (1) forward -> 2, backward -> 0
            desktop.page = 1; wait(60)
            fastFlick(210, 110)
            compare(desktop.page, 2)

            desktop.page = 1; wait(60)
            fastFlick(110, 210)
            compare(desktop.page, 0)

            // Transcription (0) forward -> 1, backward -> 3
            desktop.page = 0; wait(60)
            fastFlick(210, 110)
            compare(desktop.page, 1)

            desktop.page = 0; wait(60)
            fastFlick(110, 210)
            compare(desktop.page, 3)
        }

        function test_overflowingTranscriptHorizontalExit() {
            // Force overflowing vertical content so Flickable.interactive === true
            var lines = []
            for (var i = 0; i < 20; i++) lines.push("实时转写测试第" + (i + 1) + "行内容")
            desktop.transcriptText = lines.join("\n")
            desktop.page = 0
            wait(80)

            // Horizontal swipe right-to-left starting inside overflowing Flickable -> Home (1)
            swipe(240, 160, 70, 160)
            compare(desktop.page, 1)

            // Return to Transcription (0)
            desktop.page = 0
            wait(80)

            // Horizontal swipe left-to-right starting inside overflowing Flickable -> Menu Page 2 (3)
            swipe(70, 160, 240, 160)
            compare(desktop.page, 3)
            desktop.transcriptText = ""
        }

        function test_dynamicPageCountAndWrapForFutureMenuPage() {
            var expanded = defaultMenuItems.slice(0)
            expanded.push(["futureTool", "测试扩展", "#0A84FF"])
            desktop.menuItems = expanded
            wait(80)
            compare(desktop.menuPages.length, 3)
            compare(desktop.totalPages, 5)

            desktop.page = 0
            wait(80)
            swipe(70, 160, 240, 160)
            compare(desktop.page, 4)
            swipe(240, 160, 70, 160)
            compare(desktop.page, 0)
        }

        function test_stationaryStatusBarWithLiveModeAndDots() {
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
            // Verify live mode pill is inside the stationary statusBar
            var foundModeText = false
            for (var j = 0; j < statusBar.children.length; j++) {
                var sc = statusBar.children[j]
                if (sc.children && sc.children.length === 1 && sc.children[0].text === "会议模式") {
                    foundModeText = true
                }
            }
            verify(foundModeText)

            // Switch live mode dynamically and swipe through all pages
            desktop.modeText = "采访模式"
            wait(20)
            swipe(240, 160, 70, 160) // -> page 2
            compare(statusBar.x, sx0)
            compare(statusBar.y, sy0)
            compare(pageDots.x, dx0)
            compare(pageDots.y, dy0)

            swipe(240, 160, 70, 160) // -> page 3
            compare(statusBar.x, sx0)
            compare(statusBar.y, sy0)
            compare(pageDots.x, dx0)
            compare(pageDots.y, dy0)

            // Confirm mode pill text updated live
            var updatedModeText = false
            for (var k = 0; k < statusBar.children.length; k++) {
                var uk = statusBar.children[k]
                if (uk.children && uk.children.length === 1 && uk.children[0].text === "采访模式") {
                    updatedModeText = true
                }
            }
            verify(updatedModeText)
        }

        function test_dragOnTileDoesNotTap() {
            desktop.page = 2
            wait(60)
            swipe(86, 99, 250, 99)
            compare(desktop.page, 1)
            compare(nativeSpy.count, 0)
            compare(desktop.subpage, "")
        }

        function test_tileTapAndSubpageBackPreservesExactIndex() {
            desktop.page = 2
            wait(60)
            mouseClick(desktop, 86, 99, Qt.LeftButton)
            compare(nativeSpy.count, 1)
            compare(nativeSpy.signalArguments[0][0], "files")
            compare(desktop.page, 2)

            desktop.openFunction("music")
            compare(desktop.subpage, "music")
            desktop.back()
            compare(desktop.subpage, "")
            compare(desktop.page, 2)

            nativeSpy.clear()
            desktop.page = 3
            wait(60)
            mouseClick(desktop, 234, 99, Qt.LeftButton)
            compare(nativeSpy.count, 1)
            compare(nativeSpy.signalArguments[0][0], "memo")
            compare(desktop.page, 3)

            desktop.openFunction("translate")
            compare(desktop.subpage, "translate")
            desktop.back()
            compare(desktop.subpage, "")
            compare(desktop.page, 3)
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
