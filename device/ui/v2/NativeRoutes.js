.pragma library

// Route references verified against the matching OEM executable and v0.14.11 delta manifest.
// Context must be supplied by the existing MainView; no independent recording engine.
var base = "qrc:/sogou/qmls/"
var cloudModes = {files:2,binding:0,sync:1,queue:9,history:5,server:13}
var nativePages = {
    memo:"function_views/model_pages/MemoPage.qml",
    recordSettings:"setting_pages/RecordSettingPage.qml",
    sysSettings:"main_views/drawer_pages/SysSettingPage.qml",
    wifi:"setting_pages/WifiPage.qml",
    bluetooth:"setting_pages/BtSettingPage.qml",
    general:"setting_pages/GeneralSettingPage.qml",
    storage:"setting_pages/LocalStorage.qml",
    brightness:"setting_pages/BrightnessSetting.qml",
    date:"setting_pages/DandTSetting.qml",
    aboutDevice:"setting_pages/AboutThisPage.qml",
    aboutProject:"setting_pages/AboutUsPage.qml"
}
function open(key, ctx) {
    if(!ctx || !ctx.stack || ctx.busy()) return false
    if(Object.prototype.hasOwnProperty.call(cloudModes,key)){
        return !!ctx.stack.push(base+"setting_pages/MultiterminalSync.qml",{mode:cloudModes[key]})
    }
    if(Object.prototype.hasOwnProperty.call(nativePages,key)){
        return !!ctx.stack.push(base+nativePages[key])
    }
    if(key==="sound"){
        // Original MainView route 41 sets SingleCheckPage.type=4.
        ctx.stack.pushSettingPage(41)
        return true
    }
    if(key==="mode" || key==="noise"){
        var mode=key==="mode"
        var page=ctx.stack.push(base+"home_pages/settings_pages/"+(mode?"SettingModePage.qml":"SettingNoisePage.qml"))
        if(!page)return false
        var engine=ctx.mit
        page.initPage(mode?engine.slotGetRecordMode():engine.slotGetNoiseReduceLevel())
        // Grid-based v0.14.11 pages initialize selection without a ListView.
        page.valueChanged.connect(function(value){
            if(value<0 || ctx.busy())return
            if(mode){
                ctx.globalState.sessionMode=value
                engine.slotChooseRecordMode(value)
            }else{
                engine.slotChooseNoiseReduceLevel(value)
            }
        })
        return true
    }
    return false
}
