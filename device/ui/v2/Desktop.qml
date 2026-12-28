import QtQuick 2.9

Item {
    id: root
    width:320;height:320;clip:true
    // Host adapter: all OEM actions stay outside this visual component.
    signal openNativePage(string key)
    signal powerRequested(string action)
    signal closePower()
    property alias clockText:home.clockText
    property alias modeText:home.modeText
    property alias durationText:home.durationText
    property alias dbText:home.dbText
    property alias level:home.level
    property alias angle:home.angle
    property alias recordState:home.recordState
    property alias directionAvailable:home.directionAvailable
    property alias halfRadar:home.halfRadar
    property alias idleSamplesAvailable:home.idleSamplesAvailable
    property alias statusComponent:home.statusComponent
    property string transcriptText:""
    property string transcriptStatus:""
    property int page:1 // left=0, home=1, right=2
    property string subpage:""
    property bool powerVisible:false
    property string selectedPower:""
    property real offset:0
    property bool moving:false
    property alias menuPage:menu.currentPage
    function appendLevel(v){home.appendLevel(v)}
    function confirmMark(){home.confirmMark()}
    function showPower(){selectedPower="";powerVisible=true}
    function openFunction(key){
        if(key==="music"||key==="translate"||key==="internal"||key==="recordSettings"||key==="cloud")subpage=key
        else openNativePage(key)
    }
    function dismissPower(){powerVisible=false;selectedPower="";closePower()}
    function back(){if(powerVisible)dismissPower();else if(subpage!=="")subpage="";else page=1}
    function futureName(k){return k==="music"?"音乐播放":k==="translate"?"翻译":"内录"}
    function futureColor(k){return k==="music"?"#FF2D55":k==="translate"?"#00C7BE":"#FF5A36"}
    Rectangle{anchors.fill:parent;color:"#000"}
    Item {
        id:strip
        width:root.width*3;height:root.height
        x:-root.page*root.width+root.offset
        Behavior on x {enabled:!root.moving;NumberAnimation{duration:180;easing.type:Easing.OutCubic}}
        PagedMenu{id:menu;x:0;width:root.width;height:root.height;clockText:root.clockText;statusComponent:root.statusComponent;onReturnHome:root.page=1;onOpenFunction:root.openFunction(key)}
        RecorderHome{id:home;x:root.width;width:root.width;height:root.height}
        MouseArea{
            x:root.width;width:root.width;height:root.height
            property real sx:0
            property real sy:0
            onPressed:{var p=mapToItem(root,mouse.x,mouse.y);sx=p.x;sy=p.y;root.moving=true}
            onPositionChanged:{
                var p=mapToItem(root,mouse.x,mouse.y)
                if(pressed&&Math.abs(p.x-sx)>Math.abs(p.y-sy))root.offset=Math.max(-width,Math.min(width,p.x-sx))
            }
            onReleased:{
                var p=mapToItem(root,mouse.x,mouse.y),dx=p.x-sx,dy=p.y-sy
                root.moving=false
                if(Math.abs(dx)>=48&&Math.abs(dx)>1.3*Math.abs(dy))root.page=dx>0?0:2
                root.offset=0
            }
            onCanceled:{root.moving=false;root.offset=0}
        }
        Item{
            id:transcript;x:root.width*2;width:root.width;height:root.height
            Rectangle{anchors.fill:parent;color:"#000"}
            Text{x:14;y:6;text:root.clockText;color:"white";font.pixelSize:16}
            Text{x:14;y:39;text:"实时转文字";font.pixelSize:25;font.bold:true;color:"white"}
            Flickable{
                id:scroll;x:14;y:77;width:292;height:191;clip:true;contentHeight:transcriptBody.height
                boundsBehavior:Flickable.StopAtBounds
                property bool follow:true
                onMovementStarted:follow=false
                onMovementEnded:if(atYEnd)follow=true
                Text{id:transcriptBody;width:scroll.width;wrapMode:Text.Wrap;lineHeight:1.25;font.pixelSize:22;color:"#F5F5F7";text:root.transcriptText.length?root.transcriptText:(root.recordState===2?"开始录音后，显示实时转写内容":"");onHeightChanged:if(scroll.follow)scroll.contentY=Math.max(0,height-scroll.height)}
            }
            Text{x:14;y:276;width:292;elide:Text.ElideRight;color:"#FF9500";font.pixelSize:15;text:root.transcriptStatus}
            Row{anchors.horizontalCenter:parent.horizontalCenter;y:304;spacing:6;Repeater{model:3;Rectangle{width:6;height:6;radius:3;color:index===2?"white":"#444"}}}
            MouseArea{
                x:0;y:0;width:20;height:parent.height
                property real sx:0;property real sy:0
                onPressed:{sx=mouse.x;sy=mouse.y}
                onReleased:if(mouse.x-sx>=48&&Math.abs(mouse.x-sx)>1.4*Math.abs(mouse.y-sy))root.page=1
            }
        }
    }
    Rectangle {
        anchors.fill:parent;color:"#000";visible:root.subpage!==""
        MouseArea{
            anchors.fill:parent
            property real sx:0;property real sy:0
            onPressed:{sx=mouse.x;sy=mouse.y}
            onReleased:if(sx<=28&&mouse.x-sx>=44&&Math.abs(mouse.x-sx)>1.3*Math.abs(mouse.y-sy))root.subpage=""
        }
        Text{x:16;y:9;text:"‹";font.pixelSize:32;color:"#FF9500";MouseArea{anchors.fill:parent;anchors.margins:-8;onClicked:root.subpage=""}}
        Item {
            anchors.fill:parent;visible:root.subpage==="recordSettings"
            Text{x:40;y:12;text:"录音设置";font.pixelSize:26;font.bold:true;color:"white"}
            Repeater{
                model:[["录音模式","mode"],["降噪方式","noise"],["其他录音设置","recordSettings"]]
                delegate:Rectangle{x:14;y:64+index*78;width:292;height:64;radius:18;color:"#1C1C1E"
                    Text{x:20;anchors.verticalCenter:parent.verticalCenter;text:modelData[0];color:"white";font.pixelSize:22}
                    Text{anchors.right:parent.right;anchors.rightMargin:18;anchors.verticalCenter:parent.verticalCenter;text:"›";font.pixelSize:26;color:"#888"}
                    MouseArea{anchors.fill:parent;onClicked:root.openNativePage(modelData[1])}
                }
            }
        }
        Item {
            anchors.fill:parent;visible:root.subpage==="cloud"
            Text{x:40;y:12;text:"云同步";font.pixelSize:26;font.bold:true;color:"white"}
            Repeater{
                model:[["同步状态","sync"],["绑定 APP","binding"],["上传队列","queue"]]
                delegate:Rectangle{x:14;y:64+index*78;width:292;height:64;radius:18;color:"#1C1C1E"
                    Text{x:20;anchors.verticalCenter:parent.verticalCenter;text:modelData[0];color:"white";font.pixelSize:22}
                    Text{anchors.right:parent.right;anchors.rightMargin:18;anchors.verticalCenter:parent.verticalCenter;text:"›";font.pixelSize:26;color:"#888"}
                    MouseArea{anchors.fill:parent;onClicked:root.openNativePage(modelData[1])}
                }
            }
        }
        Item{
            anchors.fill:parent;visible:root.subpage==="music"||root.subpage==="translate"||root.subpage==="internal"
            Rectangle{anchors.horizontalCenter:parent.horizontalCenter;y:68;width:88;height:88;radius:20;color:root.futureColor(root.subpage);MenuGlyph{anchors.centerIn:parent;width:58;height:58;kind:root.subpage;accentColor:root.futureColor(root.subpage)}}
            Text{anchors.horizontalCenter:parent.horizontalCenter;y:178;text:root.futureName(root.subpage);font.pixelSize:26;font.bold:true;color:"white"}
            Text{anchors.horizontalCenter:parent.horizontalCenter;y:226;text:"正在研发中，敬请期待";font.pixelSize:19;color:"#A1A1A6";horizontalAlignment:Text.AlignHCenter}
        }
    }
    Rectangle {
        anchors.fill:parent;color:"#000";visible:root.powerVisible
        MouseArea{anchors.fill:parent}
        Rectangle{x:12;y:12;width:296;height:37;radius:18;color:"#1C1C1E";Text{anchors.centerIn:parent;text:"取消";color:"#DDD";font.pixelSize:18}MouseArea{anchors.fill:parent;onClicked:root.dismissPower()}}
        Repeater{
            model:[["关机","shutdown","#FF453A"],["重启","reboot","#303033"]]
            delegate:Item{x:20+index*148;y:83;width:132;height:190
                Rectangle{anchors.horizontalCenter:parent.horizontalCenter;width:110;height:110;radius:55;color:modelData[2]
                    Canvas{anchors.centerIn:parent;width:64;height:64
                        onPaint:{
                            var c=getContext("2d");c.clearRect(0,0,width,height);c.strokeStyle="#FFF";c.lineWidth=6;c.lineCap="round"
                            c.beginPath()
                            if(index===0){c.moveTo(32,5);c.lineTo(32,32);c.stroke();c.beginPath();c.arc(32,32,24,-0.95,4.09,false);c.stroke()}
                            else{c.arc(32,32,24,-0.7,Math.PI*1.75,false);c.stroke();c.beginPath();c.moveTo(49,6);c.lineTo(49,21);c.lineTo(34,21);c.stroke()}
                        }
                    }
                }
                Text{anchors.horizontalCenter:parent.horizontalCenter;y:129;text:modelData[0];font.pixelSize:26;color:"white"}
                MouseArea{anchors.fill:parent;onClicked:{if(root.recordState===2)root.powerRequested(modelData[1]);else root.selectedPower=modelData[1]}}
            }
        }
        Rectangle {
            anchors.fill:parent;color:"#000";visible:root.selectedPower!==""
            MouseArea{anchors.fill:parent}
            Text{x:18;y:55;width:284;wrapMode:Text.Wrap;color:"white";font.pixelSize:24;text:"当前录音尚未结束。\n请先完整保存录音。"}
            Text{x:18;y:146;width:284;wrapMode:Text.Wrap;color:"#AAA";font.pixelSize:18;text:"确认后由原厂录音流程保存，保存成功后才执行"+(root.selectedPower==="shutdown"?"关机。":"重启。")}
            Rectangle{x:14;y:224;width:140;height:62;radius:20;color:"#303033";Text{anchors.centerIn:parent;color:"white";font.pixelSize:21;text:"取消"}MouseArea{anchors.fill:parent;onClicked:root.selectedPower=""}}
            Rectangle{x:166;y:224;width:140;height:62;radius:20;color:"#FF453A";Text{anchors.centerIn:parent;color:"white";font.pixelSize:21;text:"保存并继续"}MouseArea{anchors.fill:parent;onClicked:root.powerRequested(root.selectedPower)}}
        }
    }
}
