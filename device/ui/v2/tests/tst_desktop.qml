import QtQuick 2.9
import QtTest 1.2
import ".." as V2

Item {
    width:320;height:320
    V2.Honeycomb{id:menu;anchors.fill:parent;visible:false}
    V2.RecordingWave{id:wave;width:160;height:132;visible:false}
    V2.Desktop{id:desktop;anchors.fill:parent}
    SignalSpy{id:returnSpy;target:menu;signalName:"returnHome"}
    SignalSpy{id:openSpy;target:menu;signalName:"openFunction"}
    TestCase{
        name:"E1UIV2";when:windowShown
        function init(){menu.visible=false;desktop.visible=true;desktop.page=1;desktop.subpage="";desktop.powerVisible=false;menu.panX=0;menu.panY=0;returnSpy.clear();openSpy.clear();wave.recordState=2;wave.reset()}
        function test_inventory(){
            compare(menu.entries.length,21)
            var keys={}
            for(var i=0;i<menu.entries.length;i++){var key=menu.entries[i][0];verify(!keys[key]);keys[key]=true}
            verify(keys.mode&&keys.noise&&keys.recordSettings&&keys.general&&keys.about)
            verify(keys.music&&keys.translate&&keys.internal)
            verify(!keys.settings)
        }
        function test_centerHit(){var i=menu.hit(160,160);verify(i>=0);compare(menu.entries[i][0],"mode")}
        function test_internalSwipe(){
            desktop.visible=false;menu.visible=true
            mousePress(menu,160,160,Qt.LeftButton)
            mouseMove(menu,100,160,20,Qt.LeftButton)
            mouseRelease(menu,100,160,Qt.LeftButton)
            compare(returnSpy.count,0);verify(menu.panX<0);compare(openSpy.count,0)
        }
        function test_edgeReturn(){
            desktop.visible=false;menu.visible=true
            mousePress(menu,315,160,Qt.LeftButton)
            mouseMove(menu,220,160,20,Qt.LeftButton)
            mouseRelease(menu,220,160,Qt.LeftButton)
            compare(returnSpy.count,1);compare(menu.panX,0)
        }
        function test_wave(){
            wave.recordState=0;wave.appendLevel(.4);wave.confirmMark()
            compare(wave.markCount,1);verify(wave.samples[0].marked)
            wave.recordState=1;wave.appendLevel(.8);compare(wave.samples.length,1)
            wave.recordState=0;for(var i=0;i<30;i++)wave.appendLevel(.5)
            compare(wave.samples.length,wave.capacity);compare(wave.markCount,1)
            wave.recordState=2;compare(wave.markCount,0);compare(wave.samples.length,0)
        }
        function test_fixedDesktop(){
            mousePress(desktop,160,155,Qt.LeftButton)
            mouseMove(desktop,78,155,20,Qt.LeftButton)
            mouseRelease(desktop,78,155,Qt.LeftButton)
            compare(desktop.page,2)
            desktop.page=1;wait(220)
            mousePress(desktop,160,155,Qt.LeftButton)
            mouseMove(desktop,244,155,20,Qt.LeftButton)
            mouseRelease(desktop,244,155,Qt.LeftButton)
            compare(desktop.page,0)
        }
        function test_placeholder(){
            desktop.openFunction("music");compare(desktop.subpage,"music");desktop.back();compare(desktop.subpage,"")
            desktop.openFunction("about");compare(desktop.subpage,"about")
        }
    }
}
