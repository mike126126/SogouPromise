import QtQuick 2.9
import QtTest 1.2
import ".." as V2

Item {
    width: 320
    height: 320
    V2.PagedMenu {
        id: menu
        anchors.fill: parent
        visible: false
    }
    V2.RecordingWave {
        id: wave
        width: 160
        height: 132
        visible: false
    }
    V2.Desktop {
        id: desktop
        anchors.fill: parent
    }
    SignalSpy { id: returnSpy; target: menu; signalName: "returnHome" }
    SignalSpy { id: openSpy; target: menu; signalName: "openFunction" }

    TestCase {
        name: "E1UIV2"
        when: windowShown

        function init() {
            menu.visible = false
            menu.goToPage(0)
            desktop.visible = true
            desktop.page = 1
            desktop.subpage = ""
            desktop.powerVisible = false
            returnSpy.clear()
            openSpy.clear()
            wave.recordState = 2
            wave.reset()
        }

        function test_inventory() {
            compare(menu.pages.length, 2)
            compare(menu.pages[0].length, 4)
            compare(menu.pages[1].length, 4)
            var keys = {}
            var colors = {}
            for (var p = 0; p < menu.pages.length; p++) {
                for (var i = 0; i < menu.pages[p].length; i++) {
                    var item = menu.pages[p][i]
                    verify(!keys[item[0]])
                    keys[item[0]] = item[1]
                    colors[item[0]] = item[2]
                }
            }
            // Page 1 exact matrix
            compare(menu.pages[0][0][0], "files")
            compare(menu.pages[0][0][1], "录音文件")
            compare(menu.pages[0][0][2], "#FF9500")
            compare(menu.pages[0][1][0], "recordSettings")
            compare(menu.pages[0][1][1], "录音设置")
            compare(menu.pages[0][1][2], "#0A84FF")
            compare(menu.pages[0][2][0], "music")
            compare(menu.pages[0][2][1], "音乐播放")
            compare(menu.pages[0][2][2], "#FF2D55")
            compare(menu.pages[0][3][0], "cloud")
            compare(menu.pages[0][3][1], "云同步")
            compare(menu.pages[0][3][2], "#30D158")
            // Page 2 exact matrix
            compare(menu.pages[1][0][0], "sysSettings")
            compare(menu.pages[1][0][1], "系统设置")
            compare(menu.pages[1][0][2], "#636366")
            compare(menu.pages[1][1][0], "memo")
            compare(menu.pages[1][1][1], "语音备忘")
            compare(menu.pages[1][1][2], "#AF52DE")
            compare(menu.pages[1][2][0], "translate")
            compare(menu.pages[1][2][1], "翻译")
            compare(menu.pages[1][2][2], "#00C7BE")
            compare(menu.pages[1][3][0], "internal")
            compare(menu.pages[1][3][1], "内录")
            compare(menu.pages[1][3][2], "#FF5A36")
            // Honeycomb scattered shortcuts must be gone
            verify(!keys.mode)
            verify(!keys.noise)
            verify(!keys.about)
        }

        function test_tileTapAndReturnPage() {
            desktop.visible = false
            menu.visible = true
            // Tap top-left tile on Page 1 (center of first cell: x=24+62=86, y=40+59=99)
            mouseClick(menu, 86, 99, Qt.LeftButton)
            compare(openSpy.count, 1)
            compare(openSpy.signalArguments[0][0], "files")
            compare(menu.currentPage, 0)

            // Switch to Page 2 and tap top-right tile (语音备忘: x=24+124+24+62=234, y=99)
            openSpy.clear()
            menu.goToPage(1)
            wait(220)
            mouseClick(menu, 234, 99, Qt.LeftButton)
            compare(openSpy.count, 1)
            compare(openSpy.signalArguments[0][0], "memo")
            compare(menu.currentPage, 1)
        }

        function test_leftEdgeReturnOnPage1() {
            desktop.visible = false
            menu.visible = true
            menu.goToPage(0)
            mousePress(menu, 8, 160, Qt.LeftButton)
            mouseMove(menu, 96, 160, 20, Qt.LeftButton)
            mouseRelease(menu, 96, 160, Qt.LeftButton)
            compare(returnSpy.count, 1)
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

        function test_fixedDesktop() {
            mousePress(desktop, 160, 155, Qt.LeftButton)
            mouseMove(desktop, 78, 155, 20, Qt.LeftButton)
            mouseRelease(desktop, 78, 155, Qt.LeftButton)
            compare(desktop.page, 2)
            desktop.page = 1
            wait(220)
            mousePress(desktop, 160, 155, Qt.LeftButton)
            mouseMove(desktop, 244, 155, 20, Qt.LeftButton)
            mouseRelease(desktop, 244, 155, Qt.LeftButton)
            compare(desktop.page, 0)
        }

        function test_subpagesAndPlaceholders() {
            desktop.page = 0
            // Page 1 placeholders and hubs
            desktop.openFunction("music")
            compare(desktop.subpage, "music")
            desktop.back()
            compare(desktop.subpage, "")
            compare(desktop.menuPage, 0)

            desktop.openFunction("recordSettings")
            compare(desktop.subpage, "recordSettings")
            desktop.back()
            compare(desktop.subpage, "")

            desktop.openFunction("cloud")
            compare(desktop.subpage, "cloud")
            desktop.back()
            compare(desktop.subpage, "")

            // Page 2 placeholders preserve Page 2 on back
            desktop.menuPage = 1
            desktop.openFunction("translate")
            compare(desktop.subpage, "translate")
            desktop.back()
            compare(desktop.subpage, "")
            compare(desktop.menuPage, 1)

            desktop.openFunction("internal")
            compare(desktop.subpage, "internal")
            desktop.back()
            compare(desktop.subpage, "")
            compare(desktop.menuPage, 1)
        }
    }
}
