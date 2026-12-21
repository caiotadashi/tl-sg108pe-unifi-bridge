// Called only by porta3.py after the System Info check in read.js.
// The collector never inserts this code. The target is deliberately fixed.
const operation = "__PORT3_MODE__"
if (!["inspect","preview","disable","restore"].includes(operation)) throw new Error("invalid operation")
const restore = operation === "restore"
const value = restore ? "1" : "0"
await section("Switching", "Speed/Duplex")
const settings = () => page.evaluate(() => {
  const d = window.frames.mainFrame.document
  if (d.location.href !== 'http://192.168.1.3/PortSettingRpm.htm' || d.forms.length !== 1) return null
  const f = d.forms[0]
  if (f.action !== 'http://192.168.1.3/port_setting.cgi' || f.method !== "get" ||
      Array.from(f.elements, x => x.name).filter(Boolean).join(",") !== "portid,state,speed,flowcontrol,apply,help" ||
      f.querySelectorAll('input[type=submit][name=apply][value=Apply]:enabled').length !== 1) return null
  const fields = Array.from(f.querySelectorAll('select:enabled'))
  if (fields.length !== 4 || fields[0].id !== 'portSel' || !fields[0].multiple ||
      Array.from(fields[0].options, o => o.value + "|" + o.text.trim()).join(",") !==
        Array.from({length:8}, (_,i) => (i+1) + "|Port " + (i+1)).join(",")) return null
  const rows = Array.from(d.querySelectorAll('tr')).filter(t=>t.cells.length===6)
    .map(t=>Array.from(t.cells,c=>c.innerText.trim())).filter(r=>/^Port [0-9]+$/.test(r[0]))
  if (rows.length !== 8 || rows.some((r,i)=>r[0]!=="Port "+(i+1) || !["Enabled","Disabled"].includes(r[1]))) return null
  return {rows, selected:fields.map(x=>Array.from(x.selectedOptions, o=>[o.value, o.text.trim()]))}
})
const before = await settings()
if (!before || before.selected[0].length !== 0) throw new Error("unexpected form")
const p = before.rows[2], uplink = before.rows[7]
const report = (action) => JSON.stringify({action,rows:before.rows})
if (operation === "inspect") return report("inspect")
if (restore && p[1] === "Enabled") return report("already-enabled")
if (!restore && (p.join("|") !== "Port 3|Enabled|Auto|Link Down|Off|Off" ||
    uplink.join("|") !== "Port 8|Enabled|Auto|1000MF|Off|Off" ||
    before.rows.some((r,i)=>i!==7 && (r[3]!=="Link Down" || r[1]!=="Enabled"))))
  throw new Error("topology changed")
if (restore && p[1] !== "Disabled") throw new Error("unknown state")
await browse("frame","mainFrame")
await page.select("#portSel","3")
await page.select("select[name=state]", value)
await browse("frame","main")
const after = await settings()
const expected = [[["3","Port 3"]],[[value,restore ? "Enable" : "Disable"]],[["7",""]],[["7",""]]]
if (!after || !await check() || JSON.stringify(after.selected)!==JSON.stringify(expected) ||
    JSON.stringify(before.rows)!==JSON.stringify(after.rows)) throw new Error("selection mismatch")
// Fail closed if any selector or selection changes before the click.
const apply = 'form:has(#portSel option[value="3"]:checked):not(:has(#portSel option:not([value="3"]):checked)):has(select[name=state] option[value="'+value+'"]:checked):has(select[name=speed] option[value="7"]:checked):has(select[name=flowcontrol] option[value="7"]:checked) input[type=submit][name=apply][value=Apply]'
if (!await page.evaluate(sel=>window.frames.mainFrame.document.querySelectorAll(sel).length===1,apply)) throw new Error("apply unavailable")
if (operation === "preview") return report("preview")
await browse("frame","mainFrame")
await page.click(apply)
await sleep(700)
return report(operation)
