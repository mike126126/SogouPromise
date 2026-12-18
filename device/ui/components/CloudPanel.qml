import QtQuick 2.7
import QtQuick.Controls 2.2
import com.sogou.Constant 1.0

// Standalone pairing, configuration and real recording library.
Item {
    id: root
    property int mode: 0
    property bool wifiConnected: false
    property real totalGB: 0
    property real usedGB: 0
    property int percent: totalGB>0 ? Math.max(0,Math.min(100,Math.round(usedGB/totalGB*100))) : -1
    property string operation:""
    property string message: ""
    property int selection: -1
    signal navigate(int destination, string chosenScope)
    signal openLocal()
    signal closePanel()
    signal markRequested()
    property bool overlayMode:false
    property string deletingID:""
    Timer{id:exitAfterDelete;interval:1800;onTriggered:root.closePanel()}
    function openRecord(oemId,marks){
        if(currentPlayItem.reloadData(oemId))mainWindow.push("qrc:/sogou/qmls/play_views/PlayViewsMainPage.qml",{recordType:currentPlayItem.recordType,showMarks:marks})
    }
    property var deletePopup:null
    Component.onDestruction: if(deletePopup){deletePopup.destroy();deletePopup=null}
    function deleteLocal(oemId,name){
        if(global.isRecording||global.isMemoRecording||!currentPlayItem.reloadData(oemId)||currentPlayItem.titleName!==name||!(currentPlayItem.dataFrom===Constant.DataFromLocal||currentPlayItem.downloadState===Constant.Downloaded)){stack.showDeleteMsg("本机录音状态已变化");return}
        if(!deletePopup){var c=Qt.createComponent("qrc:/sogou/qmls/public_pages/DelRecordItemAlert.qml");if(c.status!==Component.Ready){root.message="本机删除界面不可用";return}deletePopup=c.createObject(overlayMode?root.parent.parent:root);deletePopup.deleted.connect(function(ok){if(!root.deletingID)return;var id=root.deletingID;root.deletingID="";if(!ok)return;var req=new XMLHttpRequest();req.open("POST","http://127.0.0.1:18862/control/library/action");req.setRequestHeader("Content-Type","application/json");req.setRequestHeader("X-E1-Local-Control","1");req.send(JSON.stringify({id:id,action:"local_deleted",confirm:true}));exitAfterDelete.restart()})}
        deletingID=selectedFile?selectedFile.id:""
        deletePopup.showDelHint(oemId,name,true,false)
    }
    property var library:({items:[]})
    property string filter:"all"
    property var selectedFile:null
    property bool libraryPending:false
    property int selectedOEM: operation.length<64?Number(operation)||0:0
    property int lastDeletePrompt:0
    function refreshLibrary(){
        if(libraryPending)return
        libraryPending=true
        var x=new XMLHttpRequest()
        x.onreadystatechange=function(){
            if(x.readyState!==XMLHttpRequest.DONE)return
            libraryPending=false
            if(x.status!==200)return
            try{
                var v=JSON.parse(x.responseText);if(!v.items)return
                root.library=v
                if(!root.selectedFile&&root.operation.length===64){for(var k=0;k<v.items.length;k++)if(v.items[k].id===root.operation){root.selectedFile=v.items[k];break}}
                if(root.selectedOEM>0&&!root.selectedFile){for(var i=0;i<v.items.length;i++)if(v.items[i].oem_id===root.selectedOEM){root.selectedFile=v.items[i];break}}
                if(root.selectedFile){var match=null;for(var j=0;j<v.items.length;j++)if(v.items[j].id===root.selectedFile.id){match=v.items[j];break}root.selectedFile=match;if(!match&&root.mode===4&&!root.deletingID&&!exitAfterDelete.running)root.closePanel()}
                if(!v.delete_ready_oem_id)root.lastDeletePrompt=0
                if(v.delete_ready_oem_id&&v.delete_ready_oem_id!==root.lastDeletePrompt&&root.mode===4&&root.selectedFile&&v.delete_ready_oem_id===root.selectedFile.oem_id){
                    root.lastDeletePrompt=v.delete_ready_oem_id
                    var z=new XMLHttpRequest();z.open("POST","http://127.0.0.1:18862/control/library/consume-delete");z.setRequestHeader("Content-Type","application/json");z.setRequestHeader("X-E1-Local-Control","1");z.send("{}")
                    root.deleteLocal(v.delete_ready_oem_id,v.delete_ready_name)
                }
            }catch(e){}
        }
        x.open("GET","http://127.0.0.1:18862/control/library");x.send()
    }
    function fileAction(a){
        if(!selectedFile||busy)return
        busy=true;var x=new XMLHttpRequest()
        x.onreadystatechange=function(){if(x.readyState!==XMLHttpRequest.DONE)return;busy=false;try{var v=JSON.parse(x.responseText);message=x.status===200?"已提交，等待后台确认":v.error||"操作失败"}catch(e){message="操作未确认，请刷新"}}
        x.open("POST","http://127.0.0.1:18862/control/library/action");x.setRequestHeader("Content-Type","application/json");x.setRequestHeader("X-E1-Local-Control","1");x.send(JSON.stringify({id:selectedFile.id,action:a,confirm:true}))
    }
    Timer{interval:1500;repeat:true;running:root.visible&&(root.mode===1||root.mode===2||root.mode===4||root.mode===9);triggeredOnStart:true;onTriggered:root.refreshLibrary()}
    function chosenItems(){
        var result=[]
        for(var i=0;i<(library.items||[]).length;i++){
            var f=library.items[i]
            if(filter==="all"||filter==="pending"&&(f.state==="pending"||f.state==="received")||filter==="synced"&&f.state==="synced"||filter==="blocked"&&f.state==="blocked")result.push(f)
        }
        return result
    }
    function fileState(f){
        return !f.local&&!f.cloud?"需检查 · 文件不可用":f.local&&f.cloud?"已同步":f.cloud?"仅云端":f.state==="pending"?"待同步":f.state==="received"?"等待云端校验":f.state==="blocked"?"需检查":"仅本机"
    }
    Rectangle { anchors.fill: parent; color:root.overlayMode?"#151A20":"#000000";radius:root.overlayMode?9:0; border.color:root.overlayMode?"#49515B":"transparent" }
    // Standalone Go manager; loopback only. All persistent writes are validated by Go.
    property string pairState: ""
    property string origin: ""
    property string qrID: ""
    property bool bound:false
    property bool pendingBinding:false
    property bool online:false
    property bool serviceReady:false
    property int pairExpiry:0
    property bool requestPending:false
    property bool busy:false
    property string agentMessage:""
    property string confirmation:""
    property bool editorOpen:false
    property string serverAction:"config"
    property bool numberKeys:false
    property string draft:""
    property string errMessage:""
    function applyStatus(v){
        root.serviceReady=true
        root.pairState=v.state;root.origin=v.server_origin;root.qrID=v.qr_id
        root.bound=v.bound;root.pendingBinding=v.pending;root.online=v.online
        root.pairExpiry=v.expires;root.agentMessage=v.message
    }
    property var syncView:({})
    property bool syncValid:false
    property var syncRequest:null
    function queueCount(key){
        if(library.ready){var n=0;for(var i=0;i<library.items.length;i++){var f=library.items[i];if(f.state===key||key==="pending"&&f.state==="received")n++}return String(n)}
        return syncValid&&syncView.ready&&typeof syncView[key]==="number"?String(syncView[key]):"—"
    }
    function syncMessage(){
        return syncValid?(syncView.message||"等待后台初始化"):"同步状态暂不可用 · 正在重试"
    }
    function refreshSync(){
        if(syncRequest)return
        var x=new XMLHttpRequest();syncRequest=x
        x.onreadystatechange=function(){
            if(x.readyState!==XMLHttpRequest.DONE||syncRequest!==x)return
            syncRequest=null;syncDeadline.stop()
            try{var v=JSON.parse(x.responseText);syncValid=x.status===200&&typeof v.ready==="boolean";syncView=syncValid?v:({})}
            catch(e){syncValid=false;syncView=({})}
        }
        try{x.open("GET","http://127.0.0.1:18862/control/sync/status");syncDeadline.restart();x.send()}
        catch(e){syncDeadline.stop();syncRequest=null;syncValid=false;syncView=({})}
    }
    Timer{id:syncDeadline;interval:4000;repeat:false;onTriggered:{
        var x=root.syncRequest;root.syncRequest=null;root.syncValid=false;root.syncView=({})
        if(x)x.abort()
    }}
    Timer{interval:1000;repeat:true;running:root.visible&&(root.mode===1||root.mode===5||root.mode===9);triggeredOnStart:true;onTriggered:{root.refreshSync();root.refreshPair()}}
    onModeChanged:{confirmation="";errMessage="";message="";filter=mode===9?"pending":"all"}
    function refreshPair(){
        if((root.mode!==0&&root.mode!==1&&root.mode!==13&&root.mode!==5&&root.mode!==9)||!root.visible||root.requestPending||root.busy)return
        var x=new XMLHttpRequest()
        root.requestPending=true
        x.onreadystatechange=function(){
            if(x.readyState!==XMLHttpRequest.DONE)return
            root.requestPending=false
            if(x.status!==200){root.serviceReady=false;root.pairState="";return}
            try{root.applyStatus(JSON.parse(x.responseText))}catch(e){root.serviceReady=false}
        }
        x.open("GET","http://127.0.0.1:18862/control/status")
        x.send()
    }
    function control(action,data){
        if(root.busy||!root.serviceReady)return
        root.busy=true;root.errMessage=""
        var x=new XMLHttpRequest()
        x.onreadystatechange=function(){
            if(x.readyState!==XMLHttpRequest.DONE)return
            root.busy=false
            try{
                var v=JSON.parse(x.responseText)
                if(x.status===200){
                    root.applyStatus(v)
                    if(action==="config"||action==="migrate"){root.editorOpen=false;root.confirmation=""}
                    if(action==="sync/history"){root.refreshSync();root.navigate(1,"")}
                    if(action==="sync/retry"){root.refreshSync();root.message="已请求重试，空闲后继续同步"}
                }else root.errMessage=v.error||"操作失败，请稍后重试"
            }catch(e){root.errMessage="后台未响应，请稍后重试"}
        }
        x.open("POST","http://127.0.0.1:18862/control/"+action)
        x.setRequestHeader("Content-Type","application/json")
        x.setRequestHeader("X-E1-Local-Control","1")
        x.send(JSON.stringify(data||{}))
    }
    function stateText(){
        if(!root.serviceReady)return "后台服务未就绪"
        if(root.pairState==="unbinding")return "正在解除绑定"
        if(root.pairState==="migrating")return "正在迁移"
        if(root.pendingBinding)return "正在恢复绑定"
        if(root.bound)return root.online?"已绑定 · 在线":"已绑定 · 离线"
        if(root.pairState==="starting")return "正在连接服务器"
        if(root.pairState==="ready")return "等待手机扫码"
        return root.origin===""?"未配置服务器":"尚未绑定"
    }
    Timer {interval:1000;repeat:true;running:(root.mode===0||root.mode===1||root.mode===13)&&root.visible;triggeredOnStart:true;onTriggered:root.refreshPair()}
    Component {
        id: plainAction
        Item {
            property string title:""
            property color ink:"#CAD7E3"
            property bool available:true
            signal tapped()
            opacity:available?(hit.pressed?0.55:1):0.35
            Text{anchors.centerIn:parent;text:parent.title;color:parent.ink;font.pixelSize:19}
            MouseArea{id:hit;anchors.fill:parent;enabled:parent.available;onClicked:parent.tapped()}
        }
    }
    Item {
        anchors.fill:parent;visible:root.mode===0
        Image {
            x:48;y:2;width:224;height:224
            visible:root.serviceReady&&root.pairState==="ready";cache:false;smooth:false;fillMode:Image.PreserveAspectFit
            source:visible?"http://127.0.0.1:18862/pair/qr?v="+root.qrID:""
        }
        Text {visible:root.pairState==="ready";y:226;width:parent.width;horizontalAlignment:Text.AlignHCenter;color:"#A5ADB7";font.pixelSize:13;text:"5 分钟内有效 · 手机 App 扫码"}
        Row {visible:root.pairState==="ready";y:242;width:parent.width;height:35
            Loader {width:160;height:35;sourceComponent:plainAction;onLoaded:{item.title="刷新二维码";item.tapped.connect(function(){root.control("pair/start",{})})}}
            Loader {width:160;height:35;sourceComponent:plainAction;onLoaded:{item.title="取消";item.tapped.connect(function(){root.control("pair/cancel",{})})}}
        }
        Column {
            visible:root.pairState!=="ready";x:14;y:18;width:292;spacing:13
            Text {width:parent.width;horizontalAlignment:Text.AlignHCenter;font.pixelSize:24;color:root.bound?"#B7DCB1":"#F5F3EE";text:root.stateText()}
            Text {width:parent.width;horizontalAlignment:Text.AlignHCenter;wrapMode:Text.WrapAnywhere;font.pixelSize:16;color:"#A5ADB7";text:root.origin||"请在服务器设置中填写 HTTPS 地址"}
            Text {width:parent.width;horizontalAlignment:Text.AlignHCenter;wrapMode:Text.Wrap;font.pixelSize:15;color:"#D8C4A5";text:root.errMessage||root.agentMessage}
            Loader {width:parent.width;height:active?48:0;active:!root.bound&&!root.pendingBinding&&root.origin!==""&&root.serviceReady&&root.pairState!=="starting";sourceComponent:plainAction;onLoaded:{item.title="生成配对码";item.tapped.connect(function(){root.control("pair/start",{})})}}
            Loader{width:parent.width;height:active?43:0;active:root.bound;sourceComponent:plainAction;onLoaded:{item.title="解除绑定";item.ink="#D8C4A5";item.tapped.connect(function(){root.confirmation="unbind"})}}
            Loader {width:parent.width;height:40;sourceComponent:plainAction;onLoaded:{item.title="服务器设置  ›";item.tapped.connect(function(){root.navigate(13,"")})}}
        }
    }
    Item {
        anchors.fill:parent;visible:root.mode===13
        Column {
            visible:!root.editorOpen;x:14;y:6;width:292;spacing:3
            Row{width:parent.width;height:22
                Text{width:100;font.pixelSize:15;color:"#A5ADB7";text:"当前服务器"}
                Text{width:parent.width-100;horizontalAlignment:Text.AlignRight;font.pixelSize:15;color:root.bound?"#B7DCB1":"#A5ADB7";text:root.stateText()}
            }
            Text{width:parent.width;font.pixelSize:17;color:"#F5F3EE";wrapMode:Text.WrapAnywhere;text:root.origin||"未设置";maximumLineCount:2;elide:Text.ElideRight}
            Rectangle{width:parent.width;height:1;color:"#32383D"}
            Item{width:parent.width;height:50;visible:root.bound&&!root.pendingBinding
                Text{x:0;y:4;font.pixelSize:19;color:"#F5F3EE";text:"迁移服务器"}
                Text{x:0;y:29;font.pixelSize:13;color:"#A5ADB7";text:"更改地址，保留绑定及同步记录"}
                Text{anchors.right:parent.right;anchors.verticalCenter:parent.verticalCenter;font.pixelSize:22;color:"#A5ADB7";text:"›"}
                MouseArea{anchors.fill:parent;enabled:root.serviceReady&&root.pairState!=="migrating";onClicked:{root.serverAction="migrate";root.draft=root.origin.replace(/^https:\/\//,"");hostInput.text=root.draft;root.confirmation="";root.errMessage="";root.editorOpen=true}}
            }
            Rectangle{visible:root.bound&&!root.pendingBinding;width:parent.width;height:1;color:"#32383D"}
            Item{width:parent.width;height:50
                Text{x:0;y:4;font.pixelSize:19;color:"#F5F3EE";text:"更换服务器"}
                Text{x:0;y:29;font.pixelSize:13;color:"#A5ADB7";text:"连接全新的服务器，重新绑定"}
                Text{anchors.right:parent.right;anchors.verticalCenter:parent.verticalCenter;font.pixelSize:22;color:"#A5ADB7";text:"›"}
                MouseArea{anchors.fill:parent;enabled:root.serviceReady&&root.pairState!=="migrating";onClicked:{root.serverAction="config";root.draft=root.origin.replace(/^https:\/\//,"");hostInput.text=root.draft;root.confirmation="";root.errMessage="";root.editorOpen=true}}
            }
            Rectangle{visible:root.bound||root.pendingBinding;width:parent.width;height:1;color:"#32383D"}
            Loader{width:parent.width;height:active?32:0;active:root.bound||root.pendingBinding;sourceComponent:plainAction;onLoaded:{item.title="清除本机绑定";item.ink="#A5ADB7";item.tapped.connect(function(){if(root.pairState!=="migrating")root.confirmation="forget"})}}
            Text{width:parent.width;wrapMode:Text.Wrap;font.pixelSize:14;color:"#D8C4A5";text:root.errMessage||root.agentMessage}
        }
        Item {
            anchors.fill:parent;visible:root.editorOpen
            Text{x:10;y:4;width:300;elide:Text.ElideRight;font.pixelSize:14;color:root.errMessage!==""?"#EE7469":"#A5ADB7";text:root.errMessage||"HTTPS://"}
            Rectangle{x:10;y:23;width:300;height:38;color:"#161616"
                TextInput{id:hostInput;anchors.fill:parent;anchors.margins:5;clip:true;font.pixelSize:20;color:"#F5F3EE";text:root.draft;maximumLength:253;selectByMouse:true;onTextChanged:root.draft=text}
            }
            Row{x:10;y:64;width:300;height:32
                Repeater{model:[{t:"清空",a:0},{t:root.numberKeys?"abc":"123",a:1},{t:"删除",a:2}]
                    delegate:Rectangle{width:100;height:32;color:"transparent"
                        Text{anchors.centerIn:parent;text:modelData.t;font.pixelSize:18;color:"#CAD7E3"}
                        MouseArea{anchors.fill:parent;onClicked:{if(modelData.a===0)hostInput.text="";else if(modelData.a===1)root.numberKeys=!root.numberKeys;else hostInput.text=hostInput.text.slice(0,-1)}}}}
            }
            Grid{x:5;y:98;columns:10;spacing:1
                Repeater{model:root.numberKeys?"1234567890.-:".split(""):"qwertyuiopasdfghjklzxcvbnm.-:".split("")
                    delegate:Rectangle{width:30;height:40;color:tap.pressed?"#20252A":"#080808"
                        Text{anchors.centerIn:parent;text:modelData;font.pixelSize:21;color:"#F5F3EE"}
                        MouseArea{id:tap;anchors.fill:parent;onClicked:if(hostInput.text.length<253)hostInput.text+=modelData}
                    }
                }
            }
            Row{x:10;y:225;width:300;height:44
                Loader{width:150;height:44;sourceComponent:plainAction;onLoaded:{item.title="取消";item.tapped.connect(function(){root.editorOpen=false;root.confirmation="";root.errMessage=""})}}
                Loader{width:150;height:44;sourceComponent:plainAction;onLoaded:{item.title=root.serverAction==="migrate"?"验证并迁移":"保存地址";item.tapped.connect(function(){root.confirmation=root.serverAction})}}
            }
        }

    }
    Rectangle {
            anchors.fill:parent;z:100;color:"#000000";visible:root.confirmation!==""
            MouseArea { anchors.fill:parent }
            Text{x:18;y:25;width:parent.width-36;wrapMode:Text.Wrap;font.pixelSize:20;color:"#F5F3EE"
                text:root.confirmation==="delete_cloud"?"确认仅删除云端录音？":root.confirmation==="delete_both"?"先删除云端，成功后确认本机删除。":root.confirmation==="sync/history"?"上传所有已有录音？确认后将陆续同步到当前服务器，本机文件保留。":root.confirmation==="migrate"?"迁移原服务器？保留绑定、历史记录和同步进度，验证失败则保持原配置。":root.confirmation==="config"?"确认保存新地址？更换地址会解除本机绑定，旧服务器文件不会删除。":root.confirmation==="forget"?"清除本机绑定？旧服务器仍可能显示已绑定，请在旧 PWA 单独解绑。":"确认解除绑定？服务器和本地录音均保留。"}
            Text{x:18;y:134;width:parent.width-36;wrapMode:Text.Wrap;font.pixelSize:15;color:"#D8C4A5";text:root.errMessage}
            Row{x:10;y:206;width:parent.width-20;height:54
                Loader{width:parent.width/2;height:54;sourceComponent:plainAction;onLoaded:{item.title="取消";item.tapped.connect(function(){root.confirmation=""})}}
                Loader{width:parent.width/2;height:54;sourceComponent:plainAction;onLoaded:{item.title="确认";item.tapped.connect(function(){var a=root.confirmation;root.confirmation="";if(a==="config"||a==="migrate")root.control(a,{origin:"https://"+hostInput.text,confirm:true});else if(a==="delete_cloud"||a==="delete_both")root.fileAction(a);else root.control(a,{confirm:true})})}}
            }
        }
    Item {
        anchors.fill:parent;visible:root.mode===1||root.mode===5||root.mode===6
        Column{
            x:12;y:10;width:296;spacing:8
            Text{width:parent.width;wrapMode:Text.Wrap;color:"#F5F3EE";font.pixelSize:20;text:root.mode===1?root.syncMessage():root.mode===5?"历史录音同步":"本地存储空间"}
            Loader{width:parent.width;height:root.mode===1?48:0;active:root.mode===1;sourceComponent:plainAction;onLoaded:{item.title="上传队列  ›";item.tapped.connect(function(){root.navigate(9,"")})}}
            Text{visible:root.mode===1;width:parent.width;color:"#A5ADB7";font.pixelSize:16;text:"待同步 "+root.queueCount("pending")+" · 已完成 "+root.queueCount("synced")+" · 需检查 "+root.queueCount("blocked")}
            Loader{width:parent.width;height:root.mode===1?48:0;active:root.mode===1;sourceComponent:plainAction;onLoaded:{item.title="历史录音同步  ›";item.tapped.connect(function(){root.navigate(5,"")})}}
            Loader{width:parent.width;height:active?44:0;active:root.mode===1&&root.bound&&root.syncValid&&root.syncView.ready;sourceComponent:plainAction;onLoaded:{item.title="重试同步";item.tapped.connect(function(){root.control("sync/retry",{})})}}
            Loader{width:parent.width;height:root.mode===5?60:0;active:root.mode===5;sourceComponent:plainAction;onLoaded:{item.title=root.syncView.history?"已启用历史同步":"同步全部历史录音";item.tapped.connect(function(){if(root.bound&&root.syncView.ready&&!root.syncView.history&&!root.busy)root.confirmation="sync/history";else root.message="请先绑定并等待后台就绪"})}}
            Text{visible:root.mode===5;width:parent.width;wrapMode:Text.Wrap;color:"#A5ADB7";font.pixelSize:16;text:"默认仅同步新录音，手动确认后才补传历史录音。"}
            Text{visible:root.mode===6;color:"#F5F3EE";font.pixelSize:23;text:root.percent<0?"容量暂不可用":root.usedGB.toFixed(1)+" / "+root.totalGB.toFixed(1)+" GB ("+root.percent+"%)"}
            Rectangle{visible:root.mode===6;width:parent.width;height:12;color:"#30343A";Rectangle{width:parent.width*Math.max(0,root.percent)/100;height:parent.height;color:root.percent>=90?"#EE7469":"#CAD7E3"}}
            Text{width:parent.width;wrapMode:Text.Wrap;color:"#D8C4A5";font.pixelSize:15;text:root.errMessage||root.message||(root.mode===1&&root.syncView.backup_original?"原始录音待后台备份："+(root.syncView.backup_pending||0)+" 条":"本机录音默认保留")}
        }
    }
    Item{
        anchors.fill:parent;visible:root.mode===2||root.mode===9
        Column{
            id:listTop;x:10;y:3;width:300;spacing:4
            Row{
                visible:root.mode===9;spacing:8
                Repeater{model:[["待同步","pending"],["已完成","synced"],["需检查","blocked"]]
                    delegate:Text{width:94;height:40;verticalAlignment:Text.AlignVCenter;horizontalAlignment:Text.AlignHCenter;font.pixelSize:18;color:root.filter===modelData[1]?"#F5F3EE":"#929BA6";text:modelData[0]+" "+root.queueCount(modelData[1]==="pending"?"pending":modelData[1]==="synced"?"synced":"blocked");MouseArea{anchors.fill:parent;onClicked:root.filter=modelData[1]}}
                }
            }
            Text{visible:root.mode===9;width:parent.width;wrapMode:Text.Wrap;font.pixelSize:15;color:"#CAD7E3";text:root.syncMessage()+(root.syncView.current_format?" · "+root.syncView.current_format.toUpperCase()+" "+(root.syncView.size?Math.round(100*root.syncView.offset/root.syncView.size):0)+"%":"")}
            Text{width:parent.width;wrapMode:Text.Wrap;color:"#A5ADB7";font.pixelSize:14;text:!root.library.ready?"正在读取录音索引":root.library.cloud_fresh?"图标：本机 / 云端":"云端状态未刷新，列表保留上次结果"}
            Loader{width:parent.width;height:root.mode===2&&!root.library.ready?44:0;active:root.mode===2&&!root.library.ready;sourceComponent:plainAction;onLoaded:{item.title="打开本机录音";item.tapped.connect(function(){root.openLocal()})}}
        }
        ListView{
            x:10;y:listTop.height+10;width:300;height:parent.height-y;clip:true;model:root.mode===9&&root.filter==="all"?[]:root.chosenItems()
            delegate:Item{
                width:300;height:62
                Text{x:2;y:1;width:292;elide:Text.ElideRight;font.pixelSize:22;color:"#F5F3EE";text:modelData.name}
                Text{x:35;y:32;width:259;elide:Text.ElideRight;font.pixelSize:16;color:"#A5ADB7";text:root.fileState(modelData)+" · "+modelData.created}
                Rectangle{x:3;y:35;width:10;height:13;radius:2;color:"transparent";border.color:modelData.local?"#B5E3C8":"#505963";border.width:1;Rectangle{anchors.horizontalCenter:parent.horizontalCenter;anchors.bottom:parent.bottom;anchors.bottomMargin:2;width:3;height:2;color:parent.border.color}}
                Item{x:17;y:34;width:15;height:15;opacity:modelData.cloud?1:0.35;Rectangle{x:0;y:7;width:15;height:7;radius:3;color:"#9DB6CE"}Rectangle{x:4;y:2;width:10;height:10;radius:5;color:"#9DB6CE"}}
                MouseArea{anchors.fill:parent;onClicked:{
                    if(modelData.local&&root.mode===2){root.openRecord(modelData.oem_id,false)}
                    else root.navigate(4,modelData.id)
                }}
            }
            footer:Text{width:300;height:40;horizontalAlignment:Text.AlignHCenter;color:"#A5ADB7";font.pixelSize:15;text:root.library.ready&&root.chosenItems().length===0?"暂无对应录音":""}
        }
    }
    Item{
        anchors.fill:parent;visible:root.mode===4
        Component.onCompleted:if(root.operation.length===64)root.refreshLibrary()
        onVisibleChanged:if(visible)root.refreshLibrary()
        Flickable{
            anchors.fill:parent;clip:true;contentHeight:detailCol.height+10
            Column{
                id:detailCol;x:12;y:7;width:parent.width-24;spacing:3
                Text{width:parent.width;elide:Text.ElideRight;color:"#F5F3EE";font.pixelSize:22;visible:!root.overlayMode||(root.selectedFile&&root.selectedFile.original_name);text:root.selectedFile?root.selectedFile.name:"正在读取录音"}
                Text{width:parent.width;wrapMode:Text.Wrap;color:"#A5ADB7";font.pixelSize:14;text:root.selectedFile?((root.selectedFile.original_name?root.selectedFile.original_name+" · ":"")+root.fileState(root.selectedFile)+" · "+root.selectedFile.created):""}
                Repeater{
                    model:root.selectedFile?[
                        {t:"播放 / 录音详情",a:"play",ok:root.selectedFile.local&&!root.overlayMode},
                        {t:"Mark 标记",a:"marks",ok:root.selectedFile.local},
                        {t:"同步录音",a:"sync",ok:root.selectedFile.local&&!root.selectedFile.cloud},
                        {t:"仅删除本机",a:"local",ok:root.selectedFile.local},
                        {t:"仅删除云端",a:"delete_cloud",ok:root.selectedFile.cloud},
                        {t:"删除本机及云端",a:"delete_both",ok:root.selectedFile.local&&root.selectedFile.cloud}
                    ]:[]
                    delegate:Loader{
                        width:detailCol.width;height:modelData.ok?46:0;active:modelData.ok;sourceComponent:plainAction
                        onLoaded:{item.title=modelData.t;item.ink=modelData.a.indexOf("delete")===0||modelData.a==="local"?"#EE7469":"#CAD7E3";item.tapped.connect(function(){
                            if(modelData.a==="marks"&&root.overlayMode)root.markRequested()
                            else if(modelData.a==="play"||modelData.a==="marks")root.openRecord(root.selectedFile.oem_id,modelData.a==="marks")
                            else if(modelData.a==="local")root.deleteLocal(root.selectedFile.oem_id,root.selectedFile.name)
                            else if(modelData.a==="sync")root.fileAction("sync")
                            else root.confirmation=modelData.a
                        })}
                    }
                }
                Text{width:parent.width;wrapMode:Text.Wrap;font.pixelSize:14;color:"#D8C4A5";text:root.library.message||root.message||(!root.selectedFile?"请等待列表刷新":!root.selectedFile.local?"仅云端录音可在手机 App 中播放和下载。":"")}
            }
        }
    }
}
