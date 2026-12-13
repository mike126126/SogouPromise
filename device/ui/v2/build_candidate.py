#!/usr/bin/env python3
"""Developer-only local UI v2 builder; requires the owner's verified OEM.
Not an installer. Never publishes or overwrites OEM binaries.
"""
from pathlib import Path
import argparse, hashlib, importlib.util, json, os, struct, tempfile, zlib

HERE = Path(__file__).resolve().parent
OEM_HASH = "d21daad748015a655560fa13779e8d70442ba80c0b5b37f8c0d6b824ce332800"
BASE_HASH = "aaa7822bd084e827b4018d0199d1e1774825494fa6ce568b5c51ab9745a9df32"

HOME = r'''import QtQuick 2.9
import QtQuick.Controls 2.2
import "../base_widgets"
import "./record_pages"
import "./function_pages"
SogouPage {
 id:page
 property bool isHomePage:true
 enableSlidePop:false
 function moveToRecordPage(){legacy.currentIndex=0;if(v2.item)v2.item.moveHome()}
 SwipeView{id:legacy;anchors.fill:parent;clip:true;interactive:v2.status!==Loader.Ready;SogouRecordPage{id:recordPage}SogouFunctionPage{id:functionPage}onCurrentIndexChanged:if(currentIndex===1)functionPage.checkifHasNewVison()}
 Component.onCompleted:recordPage.recordSource=defaultRecordCmp
 Component{id:defaultRecordCmp;SogouDefaultRecordPage{}}
 SogouPageIndicator{count:legacy.count;currentIndex:legacy.currentIndex;anchors.bottom:legacy.bottom;anchors.horizontalCenter:legacy.horizontalCenter}
 Loader {
  id:v2
  parent:mainWindow.contentItem
  anchors.fill:parent
  z:101
  visible:status===Loader.Ready&&stack.currentItem===page&&!global.isMemoRecording
  source:"file:///userdata/e1-ui-preview-v11/V2Host.qml"
  onLoaded:{item.nativeStack=stack;item.mit=mITRecordManage;item.music=musicRecordManage;item.device=devManage;item.globalState=global;item.bluetooth=btManager;item.meetingPage=Qt.binding(function(){return mitRecordLoader.item})}
 }
}
'''
POWER = r'''import QtQuick 2.9
import QtQuick.Controls 2.2
Popup {
 id:popup
 x:0;y:0;width:320;height:320;padding:0;modal:true;focus:true
 closePolicy:Popup.NoAutoClose
 function showPoweroffToast(){popup.open()}
 Loader {id:panel;anchors.fill:parent;source:"file:///userdata/e1-ui-preview-v11/V2Power.qml";onLoaded:{item.device=devManage;item.globalState=global;item.mit=mITRecordManage;item.music=musicRecordManage;item.memo=memoRecordManager;item.translation=tongchuanRecordManage;item.dismiss.connect(function(){popup.close()})}}
 Rectangle{anchors.fill:parent;color:"#000";visible:panel.status!==Loader.Ready;Text{anchors.centerIn:parent;color:"white";font.pixelSize:20;text:"电源菜单加载失败\n点击返回";horizontalAlignment:Text.AlignHCenter}MouseArea{anchors.fill:parent;onClicked:popup.close()}}
}
'''
PATCHES = {
 "/sogou/qmls/home_pages/SogouHomePage.qml": ("3cf4c3a1761052a9e04f32096563ba1afff09fd1c58095af55b25395901dee00", HOME),
 "/sogou/qmls/public_pages/GlobalPoweroffToast.qml": ("990427399302aed315b82956236e578d198880ca5da7c522f6d60ae3c7e99e17", POWER),
}
COMPONENTS = ("Desktop.qml", "Honeycomb.qml", "MenuGlyph.qml", "RecordingWave.qml",
 "RecorderHome.qml", "NativeRoutes.js", "V2Host.qml", "V2Power.qml")

def sha(data):return hashlib.sha256(data).hexdigest()

def require(ok, message):
    if not ok:raise ValueError(message)

def load_builder():
    spec=importlib.util.spec_from_file_location("baseline_ui_builder",HERE.parent/"build_ui.py")
    module=importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module

def overlay(oem,baseline,resources):
    require(sha(oem)==OEM_HASH,"OEM binary mismatch")
    require(sha(baseline)==BASE_HASH,"Verified stable baseline required")
    original=resources(oem)
    before=resources(baseline)
    require(original.keys()==before.keys(),"Baseline resource tree mismatch")
    out=bytearray(baseline)
    changed=set()
    report=[]
    for path,(expected,text) in PATCHES.items():
        keys=[k for k in original if k[0]==path]
        require(len(keys)==1,"Ambiguous resource "+path)
        key=keys[0]
        offset,n,flags,source=original[key]
        require(sha(source)==expected,"OEM source mismatch "+path)
        require(before[key]==original[key],"Unexpected previous change "+path)
        new=text.encode("utf-8")
        payload=struct.pack(">I",len(new))+zlib.compress(new,9) if flags&1 else new
        require(len(payload)<=n,"Resource capacity exceeded "+path)
        out[offset:offset+n+4]=struct.pack(">I",len(payload))+payload+bytes(n-len(payload))
        changed.add(key)
        report.append(dict(resource=path,capacity=n,payload=len(payload),sha256=sha(new)))
    after=resources(out)
    require(after.keys()==before.keys(),"Resource tree changed")
    require(all(before[k]==after[k] for k in before if k not in changed),"Unrelated resource changed")
    require(all(after[k][3]==PATCHES[k[0]][1].encode("utf-8") for k in changed),"Overlay verification failed")
    require(len(out)==len(baseline),"Binary size changed")
    return bytes(out),report

def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--oem",required=True,type=Path)
    parser.add_argument("--output-dir",required=True,type=Path,help="New private directory; not a device path")
    args=parser.parse_args()
    raw=args.oem.read_bytes()
    require(sha(raw)==OEM_HASH,"Unsupported OEM")
    builder=load_builder()
    with tempfile.TemporaryDirectory(prefix="e1-v2-") as tmp:
        baseline=Path(tmp)/"stable"
        builder.build(args.oem,HERE.parent/"patches",baseline)
        binary,report=overlay(raw,baseline.read_bytes(),builder.resources)
    components={name:(HERE/name).read_bytes() for name in COMPONENTS}
    args.output_dir.mkdir(mode=0o700,parents=False,exist_ok=False)
    try:
        for name,data in {"SogouE1":binary,**components}.items():
            with (args.output_dir/name).open("xb") as f:
                if os.name!="nt":os.fchmod(f.fileno(),0o700)
                f.write(data)
        receipt={"status":"developer-build-only","oem_sha256":OEM_HASH,"base_sha256":BASE_HASH,
                 "output_sha256":sha(binary),"resources":report,"files":{name:sha(data) for name,data in components.items()}}
        (args.output_dir/"build-receipt.json").write_text(json.dumps(receipt,indent=2)+"\n")
    except Exception:
        # Do not delete user-owned data; a failed new directory is not installable.
        raise
    print(json.dumps(receipt,indent=2))
    print("PASS: local resource verification; NOT approved for installation.")
if __name__=="__main__":
    main()
