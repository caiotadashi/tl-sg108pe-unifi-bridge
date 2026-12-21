'use strict'
const $ = (s) => document.querySelector(s)
const glyphs = {
  add: 'M12 5v14M5 12h14',
  import: 'M12 16V3m-5 8 5 5 5-5M4 16v4h16v-4',
  refresh: 'M20 11a8 8 0 1 0-2 6M20 4v7h-7',
  close: 'M6 6l12 12M6 18 18 6',
  search: 'M16.8 16.8 21 21M18 10.5a7.5 7.5 0 1 1-15 0 7.5 7.5 0 1 1 15 0',
  box: 'M3 7h18v10H3zM6 11v2m3-2v2m3-2v2m5-2h1',
  shield: 'M12 2 4 5v6q0 6 8 11 8-5 8-11V5zM9 12l2 2 4-5',
  edit: 'm4 16-1 5 5-1L21 7l-4-4zM14 6l4 4',
  remove: 'M4 6h16m-11 0V3h6v3m-9 0 1 15h10l1-15m-8 5v6m4-6v6',
  export: 'M12 16V3m-5 5 5-5 5 5M4 16v4h16v-4',
  up: 'M12 19V5m-6 6 6-6 6 6',
  down: 'M12 5v14m-6-6 6 6 6-6',
  play: 'M6 4v16l14-8z',
  publish: 'M9 9a4 4 0 0 0 0 6m6-6a4 4 0 0 1 0 6M6 5a9 9 0 0 0 0 14M18 5a9 9 0 0 1 0 14M12 12v.1',
  pause: 'M8 5v14m8-14v14',
  info: 'M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0M12 11v5m0-9v.2',
}
const icon = (name) =>
  `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="${glyphs[name]}"/></svg>`
const esc = (s) =>
  String(s ?? '').replace(
    /[&<>"']/g,
    (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c],
  )
const button = (action, label, ico, cls = '') =>
  `<button data-act="${action}" class="${cls}">${ico ? icon(ico) : ''}${label}</button>`
const fmt = (n) => (n == null ? '—' : n.toLocaleString('pt-BR'))
const when = (n) =>
  n ? new Date(n * 1000).toLocaleString('pt-BR', { dateStyle: 'short', timeStyle: 'medium' }) : 'Sem leitura'
const states = {
  online: 'Online',
  draft: 'Rascunho',
  stale: 'Desatualizado',
  checking: 'Verificando',
  paused: 'Pausado',
  stopping: 'Pausando',
  retrying: 'Reconectando',
  failed: 'Falha na coleta',
}
const failure = {
  identity: 'A identidade não confere. Verifique IP, MAC, revisão 5.0 e firmware.',
  auth: 'O switch recusou a sessão. Confira a conta.',
  login_timeout: 'Identidade confirmada, mas o login expirou. Não houve nova tentativa.',
  subnet: 'O switch está em outra sub-rede. Confira a interface e a autorização de IP e MAC no servidor.',
  timeout: 'O switch não respondeu no prazo.',
  interface: 'Confira a interface de rede do servidor.',
  invalid: 'Verifique a sub-rede e os dados do equipamento.',
  worker: 'O leitor UDP está indisponível.',
  session: 'O arquivo de pareamento requer revisão.',
}
const settings = ['name', 'location', 'ip', 'mac', 'uplink', 'firmware', 'controller']
const fieldsFrom = (d) => Object.fromEntries(settings.map((k) => [k, d[k] ?? '']))
let data = { devices: [] },
  selected = '',
  port = 0,
  tab = 'ports',
  last = '',
  timer,
  serial = 0
const current = () => data.devices.find((d) => d.id === selected)
const label = (d) => `<span class="pill ${d.state}"><i></i>${states[d.state]}</span>`
const active = (p) => p.enabled && p.link !== 'Link Down'
const speed = (p) =>
  !p
    ? '—'
    : !p.enabled
      ? 'Desativada'
      : !active(p)
        ? 'Sem link'
        : p.link.startsWith('1000')
          ? '1 Gbps'
          : parseInt(p.link) + ' Mbps'
const notify = (s) => {
  clearTimeout(timer)
  $('#toast').textContent = s
  $('#toast').hidden = false
  timer = setTimeout(() => ($('#toast').hidden = true), 4000)
}
for (const n of ['add', 'import', 'close', 'refresh'])
  $(`[data-act="${n}"]`).insertAdjacentHTML('afterbegin', icon(n))
$('#magnifier').innerHTML = icon('search')
async function api(path = '', method = 'GET', body = {}) {
  const options =
    method === 'GET'
      ? {}
      : {
          method,
          headers: { 'Content-Type': 'application/json', 'X-Bridge': '1' },
          body: JSON.stringify(body),
        }
  const res = await fetch('/api/devices' + path, {
    ...options,
    cache: 'no-store',
    signal: AbortSignal.timeout(8000),
  })
  const reply = JSON.parse(await res.text(), (key, value, ctx) =>
    ['tx_good', 'rx_good', 'tx_bad', 'rx_bad'].includes(key) && ctx?.source ? BigInt(ctx.source) : value,
  )
  if (!res.ok) throw new Error(reply.error || 'Confira a conexão com a bridge.')
  return reply
}
async function reload(force = false) {
  const seq = ++serial
  try {
    const next = await api()
    if (seq !== serial) return
    data = next
    if (!current()) {
      selected = next.devices[0]?.id || ''
      port = 0
      tab = 'ports'
    }
    const fingerprint = JSON.stringify(next.devices, (_, v) => (typeof v === 'bigint' ? String(v) : v))
    if (force || fingerprint !== last || !$('#alert').hidden) {
      render()
      last = fingerprint
    }
    $('#alert').hidden = true
    $('#sync').innerHTML = '<i></i>Bridge online'
  } catch {
    if (seq !== serial) return
    $('#alert').hidden = false
    $('#alert').textContent =
      'Sem conexão com a bridge. Os últimos dados exibidos podem estar desatualizados.'
    $('#sync').textContent = 'Sem conexão'
  }
}
function list() {
  const q = $('#search').value.trim().toLowerCase()
  const devices = data.devices.filter((d) =>
    [d.name, d.location, d.ip, d.mac].join(' ').toLowerCase().includes(q),
  )
  $('#count').textContent = data.devices.length
  $('#list').innerHTML =
    devices
      .map(
        (d) =>
          `<button class="device" aria-pressed="${selected === d.id}" data-select="${d.id}"><span class="tile">${icon('box')}</span><span class="name">${esc(d.name)}<small>${esc(d.ip || d.location || 'Sem IP')}</small></span><i class="${d.state}" title="${states[d.state]}" aria-label="${states[d.state]}"></i></button>`,
      )
      .join('') || `<p class="muted">${q ? 'Nenhum resultado.' : 'Adicione o primeiro switch.'}</p>`
}
function render() {
  const labMode = data.mode === 'lab'
  $('#mode').textContent = labMode ? 'Bridge local' : 'Servidor Docker'
  list()
  $('#asideInfo').innerHTML =
    `<strong>${icon('shield')}Somente leitura</strong><p>${labMode ? 'Prepare os cadastros aqui e importe no servidor Docker.' : 'A coleta usa a interface ' + esc(data.iface) + '. As portas físicas ficam protegidas.'}</p>`
  const d = current()
  const root = $('#detail')
  if (!d) {
    root.innerHTML = `<div class="empty">${icon('box')}<h2>Conecte o primeiro switch</h2><p>Importe um cadastro ou comece com o nome do equipamento.</p>${button('add', 'Adicionar switch', 'add', 'primary')}</div>`
    return
  }
  const st = d.status,
    snap = st.snapshot,
    ports = snap?.ports || [],
    up = ports.filter(active).length
  const ready = d.ip && d.mac && d.firmware && d.uplink
  const info = `<div class="intro"><div class="title"><span class="eyebrow">${esc(d.location || 'Sem ambiente')}</span><div class="nameline"><h2>${esc(d.name)}</h2>${label(d)}</div><div class="subline">TP-Link TL-SG108PE <span>V5.0</span> <b>·</b> ${esc(d.ip || 'Sem IP')}</div></div>
 <div class="actions">${d.lab ? '<span class="lock">' + icon('shield') + 'Leitura</span>' : (d.monitoring ? button('pause', 'Pausar', 'pause') : button('edit', ready ? 'Editar' : 'Completar cadastro', 'edit', ready ? '' : 'primary')) + (!labMode && ready && !d.monitoring ? button('start', 'Iniciar coleta', 'play', 'primary') : '') + (labMode ? button('export', 'Exportar', 'export') : '')}</div></div>`
  let notice = ''
  if (d.error) notice = failure[d.error]
  else if (d.state === 'stale') notice = 'Leitura expirada. Os dados abaixo são da última amostra.'
  else if (!d.lab && labMode)
    notice = 'Cadastro local. Exporte o arquivo e importe na bridge do servidor para iniciar a coleta.'
  else if (!d.lab && !ready) notice = 'Complete o cadastro para iniciar a coleta em modo de leitura.'
  else if (d.state === 'checking') notice = 'Aguardando duas leituras válidas antes de liberar o anúncio.'
  else if (!d.lab && !d.monitoring) notice = 'Coleta parada. Nenhum dado é enviado ao UniFi.'
  const attr = (title, val) => `<div><span>${title}</span><strong>${val}</strong></div>`
  const adopted = st.adopted
    ? 'Adotado'
    : d.publishing
      ? 'Aguardando adoção'
      : d.controller
        ? 'Destino salvo'
        : 'Sem destino'
  const summary = `<div class="metrics">${attr('Portas com link', snap ? up + ' <em>/ 8</em>' : '—')}${attr('Uplink', d.uplink ? 'Porta ' + d.uplink : '—')}${attr('UniFi', adopted)}${attr('Última leitura', when(snap?.observed))}</div>`
  const face = Array.from({ length: 8 }, (_, i) => {
    const p = ports[i],
      n = i + 1
    return `<button data-port="${n}" aria-pressed="${port === n}" aria-label="Porta ${n}, ${speed(p)}" class="jack ${p && active(p) ? 'linked' : ''} ${d.uplink === n ? 'uplink' : ''}" title="Porta ${n} · ${speed(p)}"><span class="led"></span><span class="socket"><span></span></span><strong>${n}${d.uplink === n ? icon('up') : ''}</strong></button>`
  }).join('')
  const chassis = `<div class="board ${st.stale ? 'old' : ''}"><div class="rack"><div class="stamp">${icon('box')}<b>TL-SG108PE</b><small>GIGABIT SWITCH</small></div><div class="jacks">${face}</div></div>
 <div class="legend"><span><i class="${st.stale ? 'stale' : 'online'}"></i>${st.stale ? 'Último link' : 'Com link'}</span><span><i></i>Sem link</span><span>${icon('up')}Uplink</span><span class="last">${snap ? esc(snap.source?.toUpperCase() || 'Local') : 'Sem amostra'}</span></div></div>`
  const pane = `<div class="pane"><div class="tabs">${[
    ['ports', 'Portas'],
    ['unifi', 'UniFi'],
    ['config', 'Cadastro'],
  ]
    .map(([k, v]) => `<button data-tab="${k}" aria-pressed="${tab === k}">${v}</button>`)
    .join(
      '',
    )}</div><div id="table">${tab === 'ports' ? portTable(ports, d) : otherTab(d, labMode)}</div></div>`
  root.innerHTML =
    `<section class="card">${info}${notice ? `<div class="notice">${icon('info')}${esc(notice)}</div>` : ''}${summary}${snap ? chassis : ''}</section>` +
    pane
}
function portTable(ports, d) {
  if (!ports.length) {
    if (!d.lab && d.state === 'draft') {
      const steps = [
        ['Endereço IPv4', d.ip],
        ['MAC físico', d.mac],
        ['Firmware', d.firmware],
        ['Uplink', d.uplink ? 'Porta ' + d.uplink : ''],
        ['Controladora UniFi', d.controller],
      ]
      return `<div class="steps"><h2>Preparação do switch</h2><p>Confira a revisão 5.0 e os dados em System Info. Identifique a porta que conecta o switch à rede.</p>${steps.map(([k, v]) => `<div class="step ${v ? 'done' : ''}"><i></i>${k}<span>${esc(v || 'Pendente')}</span></div>`).join('')}</div>`
    }
    return '<p class="placeholder">As oito portas aparecerão após a primeira leitura válida.</p>'
  }
  const rows = ports
    .filter((p) => !port || p.index === port)
    .map(
      (p) =>
        `<tr><td><button class="portnumber" data-port="${p.index}">${p.index}${d.uplink === p.index ? icon('up') : ''}</button></td><td><i class="${active(p) ? (d.status.stale ? 'stale' : 'online') : ''}"></i>${speed(p)}</td><td>${fmt(p.rx_good)}</td><td>${fmt(p.tx_good)}</td><td>${fmt(p.rx_bad)} / ${fmt(p.tx_bad)}</td></tr>`,
    )
    .join('')
  return `${port ? `<button class="unfilter" data-port="0">${icon('close')}Porta ${port} · Mostrar todas</button>` : ''}<div class="scroll"><table><thead><tr><th>Porta</th><th>Link</th><th>${icon('down')}RX <small>pacotes</small></th><th>${icon('up')}TX <small>pacotes</small></th><th>Erros <small>RX / TX</small></th></tr></thead><tbody>${rows}</tbody></table></div>`
}
function otherTab(d, labMode) {
  const st = d.status
  const kv = (k, v) => `<div><dt>${k}</dt><dd>${esc(v || '—')}</dd></div>`
  const block =
    tab === 'config'
      ? kv('Ambiente', d.location) +
        kv('IP físico', d.ip) +
        kv('MAC físico', d.lab ? 'Protegido na bancada' : d.mac) +
        kv('Firmware', d.firmware) +
        kv('Uplink', d.uplink ? 'Porta ' + d.uplink : '')
      : kv(
          'Controladora',
          d.lab ? 'UniFi de laboratório' : d.controller ? d.controller + ':8080' : 'Não definida',
        ) +
        kv('MAC virtual', d.virtual_mac) +
        kv('Anúncio', d.publishing && !st.stale ? 'Ativo' : 'Pausado') +
        kv('Última tentativa', st.last_attempt ? when(st.last_attempt) : '') +
        kv('Resposta', st.message)
  const buttons =
    tab === 'config' && !d.lab
      ? (labMode ? '' : button('export', 'Exportar cadastro', 'export')) +
        (!d.monitoring && !st.adopted ? button('remove', 'Excluir', 'remove', 'danger') : '')
      : ''
  const publish =
    tab === 'unifi' && !labMode && !d.publishing && d.state === 'online' && d.controller
      ? button('publish', 'Anunciar ao UniFi', 'publish', 'primary')
      : ''
  const labProfile =
    tab === 'unifi' && d.lab
      ? kv('Portas virtuais ativadas', st.virtual?.enable?.join(', ')) +
        kv('Portas virtuais desativadas', st.virtual?.disable?.join(', ')) +
        kv(
          'Último perfil',
          st.plan?.protected
            ? 'Recusado por incluir a porta de gestão.'
            : st.plan?.invalid
              ? 'Recusado por dados inválidos.'
              : st.virtual
                ? 'Perfil virtual salvo.'
                : 'Aguardando perfil.',
        )
      : ''
  return `<div class="metadata"><dl>${block}${labProfile}</dl>${tab === 'unifi' ? '<p>A controladora recebe um US 8 virtual. O painel não aplica comandos de configuração ao TP-Link.</p>' : ''}<div class="actions">${buttons}${publish}</div></div>`
}

const dialog = $('#dialog'),
  form = $('#form'),
  submit = $('#form [type=submit]')
let operation, subject
function show(action, d = {}) {
  operation = action
  subject = d.id
  const entry = (k, title, placeholder = '', extra = '') =>
    `<label>${title}<input name="${k}" value="${esc(d[k])}" placeholder="${placeholder}" ${extra}></label>`
  const values = [
    entry('name', 'Nome *', 'Switch da sala', 'required maxlength="48"'),
    entry('location', 'Ambiente', 'Casa', 'maxlength="48"'),
    entry('ip', 'IPv4 do switch', '192.168.1.20', 'inputmode="decimal"'),
    entry('mac', 'MAC físico', '00:11:22:33:44:55', 'maxlength="17"'),
    entry('firmware', 'Firmware completo', '1.0.0 Build 20220531 Rel.35386'),
    `<label>Uplink<select name="uplink"><option value="0">Definir depois</option>${Array.from({ length: 8 }, (_, i) => `<option ${d.uplink === i + 1 ? 'selected' : ''} value="${i + 1}">Porta ${i + 1}</option>`).join('')}</select></label>`,
    entry('controller', 'IPv4 da controladora UniFi', 'IP do servidor', 'inputmode="decimal"'),
  ]
  let title, html, ok
  switch (action) {
    case 'start':
      title = 'Iniciar coleta'
      ok = 'Iniciar coleta'
      html = `<p>Confirme a conta de ${esc(d.name)} em ${esc(d.ip)}. Os dados de acesso ficam na memória até a pausa ou o reinício. O anúncio ao UniFi é separado.</p>${entry('username', 'Usuário', '', 'required autocomplete="off"')}${entry('password', 'Senha', '', 'type="password" required autocomplete="new-password"')}`
      break
    case 'publish':
      title = 'Anunciar ao UniFi'
      ok = 'Anunciar'
      html = `<p>Enviar os dados de ${esc(d.name)} a ${esc(d.controller)} na porta 8080? O switch virtual usa o MAC ${esc(d.virtual_mac)}. A adoção é feita na controladora.</p>`
      break
    case 'pause':
      title = 'Pausar coleta'
      ok = 'Pausar'
      html = `<p>Interromper a leitura e os anúncios de ${esc(d.name)}? O pareamento fica salvo. Para retomar, informe a conta novamente.</p>`
      break
    case 'remove':
      title = 'Excluir cadastro'
      ok = 'Excluir'
      html = `<p>Excluir ${esc(d.name)} desta bridge? O equipamento físico fica intacto.</p>`
      break
    default:
      title =
        action === 'edit' ? 'Editar switch' : action === 'import' ? 'Revisar cadastro' : 'Adicionar switch'
      ok = action === 'edit' ? 'Salvar alterações' : 'Salvar cadastro'
      html = `<p>TL-SG108PE V5.0 · Só o nome é obrigatório para salvar. Use os dados de System Info para ativar a coleta no servidor.</p><div class="fields">${values.join('')}</div><p class="hint">O cadastro não conecta ao switch nem ao UniFi.</p>`
  }
  $('#dialog-title').textContent = title
  $('#fields').innerHTML = html
  $('.problem').hidden = true
  submit.className = action === 'remove' ? 'danger' : 'primary'
  submit.textContent = ok
  dialog.showModal()
  form.querySelector('input')?.focus()
}
dialog.addEventListener('close', () => {
  $('#fields').replaceChildren()
})
form.onsubmit = async (e) => {
  e.preventDefault()
  const body = Object.fromEntries(new FormData(form))
  let path = subject ? '/' + subject : '',
    method = 'POST'
  if (operation === 'edit') {
    method = 'PUT'
  }
  if (['edit', 'import', 'add'].includes(operation)) {
    body.uplink = Number(body.uplink)
    for (const k of settings) if (typeof body[k] === 'string') body[k] = body[k].trim()
  } else if (operation === 'remove') {
    method = 'DELETE'
  } else path += '/' + operation
  submit.disabled = true
  try {
    const r = await api(path, method, body)
    selected = method === 'DELETE' ? '' : r.id
    tab = ['start', 'publish', 'pause'].includes(operation) ? 'unifi' : 'config'
    port = 0
    $('#search').value = ''
    dialog.close()
    await reload(true)
    notify(
      {
        start: 'Coleta iniciada',
        publish: 'Anúncio habilitado',
        pause: 'Pausa solicitada',
        remove: 'Cadastro excluído',
      }[operation] || 'Cadastro salvo',
    )
  } catch (err) {
    $('.problem').textContent = err.message
    $('.problem').hidden = false
  } finally {
    submit.disabled = false
  }
}
$('#file').onchange = async (e) => {
  const file = e.target.files[0]
  if (!file) return
  e.target.value = ''
  try {
    if (file.size > 4096) throw Error()
    const d = JSON.parse(await file.text())
    if (
      typeof d?.name !== 'string' ||
      Object.keys(d).some(
        (k) => !settings.includes(k) || typeof d[k] !== (k === 'uplink' ? 'number' : 'string'),
      )
    )
      throw Error()
    show('import', fieldsFrom(d))
  } catch {
    notify('Use um cadastro JSON exportado pela bridge.')
  }
}
$('#search').oninput = list
document.addEventListener('click', async (e) => {
  const el = e.target.closest('button')
  if (!el || (el.type === 'submit' && el.form)) return
  const { act, select, tab: next, port: n } = el.dataset
  if (select || next || n != null) {
    if (select) selected = select
    tab = next || 'ports'
    port = n != null && port !== Number(n) ? Number(n) : 0
    render()
    if (select && matchMedia('(max-width:760px)').matches) $('#detail').scrollIntoView({ block: 'start' })
    return
  }
  switch (act) {
    case 'refresh':
      el.disabled = true
      await reload(true)
      el.disabled = false
      if ($('#alert').hidden) notify('Painel atualizado')
      break
    case 'import':
      $('#file').click()
      break
    case 'export': {
      const blob = new Blob([JSON.stringify(fieldsFrom(current()), null, 2)], { type: 'application/json' })
      const link = document.createElement('a')
      link.href = URL.createObjectURL(blob)
      link.download = 'switch-' + selected + '.json'
      link.click()
      setTimeout(() => URL.revokeObjectURL(link.href), 1000)
      break
    }
    case 'close':
      dialog.close()
      break
    case 'add':
      show('add')
      break
    default:
      if (act) show(act, current())
  }
})
reload(true)
setInterval(() => {
  if (!document.hidden && !dialog.open) reload()
}, 5000)
