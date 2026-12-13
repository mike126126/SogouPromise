import QtQuick 2.9

// Independent E1 launcher; host owns actual page routing and recording.
Item {
    id: root
    width: 320; height: 320
    signal openFunction(string key)
    signal returnHome()
    property real panX: 0
    property real panY: 0
    property bool dragging: false
    property bool edgeGesture: false
    property real startX: 0
    property real startY: 0
    property real initialX: 0
    property real initialY: 0
    property real edgeWidth: 20
    property real threshold: 9
    property real velocityX: 0
    property real velocityY: 0
    property real lastX: 0
    property real lastY: 0
    property double lastTime: 0
    Timer {
        id: coast; interval: 16; repeat: true
        onTriggered: {
            var b=root.bounds(), nx=root.panX+root.velocityX, ny=root.panY+root.velocityY
            root.panX=root.clamp(nx,b[0],b[1]);root.panY=root.clamp(ny,b[2],b[3])
            root.velocityX=nx===root.panX?root.velocityX*0.86:0
            root.velocityY=ny===root.panY?root.velocityY*0.86:0
            if(Math.abs(root.velocityX)+Math.abs(root.velocityY)<0.5)stop()
        }
    }
    property var entries: [
        ["date","日期时间","#636366",0,-2],
        ["about","关于","#636366",1,-2],
        ["brightness","屏幕亮度","#DBA209",2,-2],
        ["history","历史录音同步","#30B958",-1,-1],
        ["wifi","Wi-Fi","#0A84FF",0,-1],
        ["bluetooth","蓝牙","#007AFF",1,-1],
        ["storage","存储空间","#32ADE6",2,-1],
        ["sync","同步状态","#32ADE6",-2,0],
        ["files","录音文件","#0A84FF",-1,0],
        ["mode","录音模式","#FF9500",0,0],
        ["noise","降噪方式","#5856D6",1,0],
        ["server","服务器设置","#5856D6",2,0],
        ["binding","绑定 APP","#30B958",-2,1],
        ["memo","语音备忘","#BF5AF2",-1,1],
        ["recordSettings","录音设置","#FF9500",0,1],
        ["general","通用设置","#636366",1,1],
        ["music","音乐播放器","#FA2D55",-2,2],
        ["translate","翻译机","#0A84FF",-1,2],
        ["internal","内录","#FF9500",0,2],
        ["queue","上传队列","#32ADE6",1,2],
        ["sound","声音设置","#FF9500",0,3]
    ]
    property real pitch: 76
    property real rowPitch: 65.82
    function cx(e) { return width/2 + (e[3]+(Math.abs(e[4])%2)*0.5)*pitch+panX }
    function cy(e) { return height/2 + e[4]*rowPitch+panY }
    function diameter(e) {
        var d=Math.sqrt(Math.pow(cx(e)-width/2,2)+Math.pow(cy(e)-height/2,2))
        return Math.max(34,70-d*0.16)
    }
    function clamp(v,lo,hi) { return Math.min(hi,Math.max(lo,v)) }
    function bounds() {
        var minX=0,maxX=0,minY=0,maxY=0
        for(var i=0;i<entries.length;i++){
            var e=entries[i], x=(e[3]+(Math.abs(e[4])%2)*0.5)*pitch,y=e[4]*rowPitch
            minX=Math.min(minX,x);maxX=Math.max(maxX,x)
            minY=Math.min(minY,y);maxY=Math.max(maxY,y)
        }
        return [-maxX,-minX,-maxY,-minY]
    }
    function hit(x,y) {
        var best=-1,dist=1e9
        for(var i=0;i<entries.length;i++){
            var e=entries[i],d=Math.sqrt(Math.pow(x-cx(e),2)+Math.pow(y-cy(e),2))
            if(d<=diameter(e)/2&&d<dist){best=i;dist=d}
        }
        return best
    }
    clip:true
    Rectangle { anchors.fill:parent; color:"#000000" }
    Repeater {
        model:root.entries
        delegate:Rectangle {
            width:root.diameter(modelData);height:width;radius:width/2
            x:root.cx(modelData)-width/2;y:root.cy(modelData)-height/2
            color:modelData[2]
            visible:x+width>0&&x<root.width&&y+height>0&&y<root.height
            MenuGlyph { anchors.centerIn:parent;width:parent.width*0.60;height:width;kind:modelData[0] }
        }
    }
    MouseArea {
        anchors.fill:parent
        onPressed:{
            coast.stop();root.velocityX=0;root.velocityY=0
            root.lastX=mouse.x;root.lastY=mouse.y;root.lastTime=Date.now()
            root.startX=mouse.x;root.startY=mouse.y
            root.initialX=root.panX;root.initialY=root.panY
            root.edgeGesture=mouse.x>=width-root.edgeWidth
            root.dragging=false
        }
        onPositionChanged:{
            if(!pressed)return
            var dx=mouse.x-root.startX,dy=mouse.y-root.startY
            if(Math.abs(dx)+Math.abs(dy)>root.threshold)root.dragging=true
            if(root.dragging&&!root.edgeGesture){
                var now=Date.now(),dt=Math.max(1,now-root.lastTime)
                root.velocityX=root.clamp((mouse.x-root.lastX)*16/dt,-18,18)
                root.velocityY=root.clamp((mouse.y-root.lastY)*16/dt,-18,18)
                root.lastX=mouse.x;root.lastY=mouse.y;root.lastTime=now
                var b=root.bounds()
                root.panX=root.clamp(root.initialX+dx,b[0],b[1])
                root.panY=root.clamp(root.initialY+dy,b[2],b[3])
            }
        }
        onReleased:{
            var dx=mouse.x-root.startX,dy=mouse.y-root.startY
            if(root.edgeGesture&&dx<=-48&&Math.abs(dx)>1.4*Math.abs(dy)){
                root.returnHome()
            }else if(root.dragging&&!root.edgeGesture&&Date.now()-root.lastTime<90){
                if(Math.abs(root.velocityX)+Math.abs(root.velocityY)>0.5)coast.start()
            }else if(!root.dragging&&Math.abs(dx)+Math.abs(dy)<=root.threshold){
                var i=root.hit(mouse.x,mouse.y)
                if(i>=0)root.openFunction(root.entries[i][0])
            }
            root.dragging=false;root.edgeGesture=false
        }
        onCanceled:{root.dragging=false;root.edgeGesture=false}
    }
}
