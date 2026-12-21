// Executed by Ardia on the Mac. Only select the existing dedicated lab tab.
await browse('tab', '__LAB_TAB__')
await browse('frame', 'main')
const check = () => page.evaluate(() =>
  location.href === 'http://192.168.1.3/' && document.title === 'TL-SG108PE' &&
  !!window.frames.bottomLeftFrame && !!window.frames.mainFrame)
async function section(name, label) {
  if (!(await check())) throw new Error("wrong tab or signed out")
  await browse('frame', 'bottomLeftFrame')
  await page.click('xpath=//a[normalize-space(.)="' + name + '"]')
  await browse('frame', 'main')
  for (let i = 0; i < 25; i++) {
    if (await page.evaluate(text => window.frames.mainFrame?.document.body?.innerText.includes(text), label)) return
    await sleep(120)
  }
  throw new Error("panel unavailable")
}
await section("System", "Firmware Version")
const identity = await page.evaluate(() => {
  const rows = window.frames.mainFrame.document.body.innerText.split('\n').map(row=>row.split('\t').map(x=>x.trim()))
  const field = name => rows.find(row => row[0] === name)?.[1]
  return { match:field("MAC Address")?.toUpperCase()==='__LAB_MAC__' && field("IP Address")==='192.168.1.3',
           model:field("Hardware Version"), firmware:field("Firmware Version") }
})
if (!identity.match || identity.model !== "TL-SG108PE 5.0" ||
    identity.firmware !== "1.0.0 Build 20220531 Rel.35386") throw new Error("unexpected unit")
// PORT3_VERIFIED_HOOK
await section("Monitoring", "TxGoodPkt")
const ports = await page.evaluate(() => {
  const rows = window.frames.mainFrame.document.body.innerText.split('\n').map(row=>row.split('\t').map(x=>x.trim()))
  if (!rows.some(r=>r.join('|')==='Port|Status|Link Status|TxGoodPkt|TxBadPkt|RxGoodPkt|RxBadPkt')) return []
  return rows.filter(r=>/^Port [0-9]+$/.test(r[0])).map(r=>{
    const [label,enabled,link,...counts]=r
    if (!/^(Enabled|Disabled)$/.test(enabled) || counts.length!==4 ||
        counts.some(x=>!/^\d+$/.test(x) || !Number.isSafeInteger(Number(x)))) return null
    return {index:Number(label.slice(5)),enabled:enabled==='Enabled',link,
            tx_good:Number(counts[0]),tx_bad:Number(counts[1]),rx_good:Number(counts[2]),rx_bad:Number(counts[3])}
  })
})
if (!(await check()) || ports.length!==8 || ports.some((p,i)=> !p || p.index!==i+1)) throw new Error('unexpected port table')
return JSON.stringify({model:identity.model,firmware:identity.firmware,ports})
