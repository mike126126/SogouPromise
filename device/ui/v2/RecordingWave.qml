import QtQuick 2.9
// Host supplies measured amplitude samples, native record recordState and confirmed marks.
// No microphone is opened by this component.
Item {
    id: root
    property int recordState: 2 // OEM: 0 recording, 1 paused, 2 idle
    property int capacity: 18
    property var samples: []
    property int sequence: 0
    property int markCount: 0
    property bool hasLiveIdleSamples: false
    property var idleShape: [0.12,0.25,0.46,0.31,0.61,0.8,0.53,0.24,0.42,0.71,0.94,0.65,0.36,0.58,0.78,0.46,0.25,0.11]
    property color activeColor: "#FF9500"
    function reset() { samples=[];sequence=0;markCount=0 }
    onRecordStateChanged: {
        if(recordState===2 || recordState===0 && lastState===2)reset()
        lastState=recordState
    }
    property int lastState: 2
    function appendLevel(level) {
        if(recordState===1 || typeof level!=="number" || !isFinite(level))return
        var list=samples.slice(0)
        list.push({value:Math.max(0,Math.min(1,level)),marked:false,sequence:++sequence})
        while(list.length>capacity)list.shift()
        samples=list
    }
    function confirmMark() {
        if(recordState!==0 && recordState!==1)return
        var list=samples.slice(0)
        if(list.length){
            var s=list[list.length-1]
            list[list.length-1]={value:s.value,marked:true,sequence:s.sequence}
            samples=list
        }else{
            samples=[{value:0,marked:true,sequence:++sequence}]
        }
        markCount++
    }
    Repeater {
        model:root.capacity
        delegate:Item {
            property int sampleIndex:index-(root.capacity-root.samples.length)
            property var sample:sampleIndex>=0?root.samples[sampleIndex]:null
            property real amplitude:sample?sample.value:(root.recordState===2&&!root.hasLiveIdleSamples?root.idleShape[index%root.idleShape.length]:0)
            width:root.width/root.capacity;height:root.height
            x:index*width
            Rectangle {
                anchors.centerIn:parent
                width:Math.max(2,parent.width*0.57)
                height:Math.max(4,amplitude*(parent.height-18))
                radius:width/2
                color:root.recordState===2?"#48484B":root.recordState===1?"#99631F":root.activeColor
            }
            Rectangle {visible:sample!==null&&sample!==undefined&&sample.marked===true&&root.recordState!==2; width:1;height:parent.height-10;anchors.centerIn:parent;color:"#FFD60A"}
            Rectangle {visible:sample!==null&&sample!==undefined&&sample.marked===true&&root.recordState!==2;width:9;height:6;x:parent.width/2;y:3;color:"#FFD60A";radius:1}
        }
    }
}
