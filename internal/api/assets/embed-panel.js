// The feedback panel, loaded on the first click by embed.js. A modal <dialog> in a shadow root: the browser keeps the
// focus inside, makes the page behind it inert, shows it above a full-screen game, and closes it on Esc / Back.
const KINDS = ['praise', 'issue', 'idea'];
const T = {
  en: { title: 'Feedback', text: 'What would you like to say?', praise: 'Works well', issue: 'Problem', idea: 'New feature', optional: 'Optional', image: 'Add a screenshot', imageNote: 'Kept for 30 days', remove: 'Remove screenshot', contact: 'Email or other contact', contactNote: 'Optional. Used only to reply to you.', signIn: 'Sign in with Integ.Life', anon: 'Sending without signing in.', as: 'Sending as {name}, with your account email so we can reply.', asAnon: 'Send without my name', asMe: 'Send as {name}', waiting: 'Finish signing in in the new window. What you wrote stays here.', blocked: 'The browser blocked the sign-in window. Allow it, or send without signing in.', send: 'Send', sending: 'Sending…', sent: 'Got it, thank you!', another: 'Write another', close: 'Close', failed: 'Not sent. Your text is still here; please try again.', busy: 'A lot of feedback came from your network just now. Your text is still here; try again in a few minutes.', badImage: 'This image cannot be used. Choose a JPEG, PNG or WebP up to 12 MB.', context: 'Also sent: the site, page address, tool or game name, language, browser, screen size and site version. Nothing you entered on the page itself.', empty: 'Write something first.' },
  zh: { title: '反馈', text: '想说点什么？', praise: '好用', issue: '有问题', idea: '想要新功能', optional: '选填', image: '附一张截图', imageNote: '保留 30 天', remove: '去掉截图', contact: '邮箱或其他联系方式', contactNote: '选填，只用来回复你。', signIn: '用 Integ.Life 登录', anon: '现在是不登录发送。', as: '以 {name} 的身份发送，会带上账户邮箱，方便回复。', asAnon: '改为匿名发送', asMe: '以 {name} 的身份发送', waiting: '请在新窗口里完成登录，你写的内容会留在这里。', blocked: '浏览器拦下了登录窗口。请允许弹出，或者直接匿名发送。', send: '发送', sending: '正在发送…', sent: '收到了，谢谢！', another: '再写一条', close: '关闭', failed: '没有发出去。你写的内容还在，请再试一次。', busy: '刚才从你的网络发来的反馈有点多。你写的内容还在，请过几分钟再试。', badImage: '这张图片用不了。请选 12 MB 以内的 JPEG、PNG 或 WebP。', context: '会一起发送：站点、页面地址、工具或游戏名、界面语言、浏览器、屏幕大小和站点版本。不含你在页面里输入的内容。', empty: '先写点内容吧。' },
  es: { title: 'Comentarios', text: '¿Qué quieres contarnos?', praise: 'Funciona bien', issue: 'Hay un problema', idea: 'Nueva función', optional: 'Opcional', image: 'Añadir una captura', imageNote: 'Se guarda 30 días', remove: 'Quitar la captura', contact: 'Correo u otro contacto', contactNote: 'Opcional. Solo para responderte.', signIn: 'Iniciar sesión con Integ.Life', anon: 'Se envía sin iniciar sesión.', as: 'Se envía como {name}, con el correo de tu cuenta para poder responderte.', asAnon: 'Enviar sin mi nombre', asMe: 'Enviar como {name}', waiting: 'Termina de iniciar sesión en la ventana nueva. Tu texto se queda aquí.', blocked: 'El navegador bloqueó la ventana de inicio de sesión. Permítela o envía sin iniciar sesión.', send: 'Enviar', sending: 'Enviando…', sent: 'Recibido, ¡gracias!', another: 'Escribir otro', close: 'Cerrar', failed: 'No se envió. Tu texto sigue aquí; inténtalo de nuevo.', busy: 'Han llegado muchos comentarios desde tu red. Tu texto sigue aquí; inténtalo en unos minutos.', badImage: 'No se puede usar esta imagen. Elige un JPEG, PNG o WebP de hasta 12 MB.', context: 'También se envía: el sitio, la dirección de la página, el nombre de la herramienta o juego, el idioma, el navegador, el tamaño de pantalla y la versión del sitio. Nada de lo que escribiste en la página.', empty: 'Escribe algo primero.' },
  hi: { title: 'प्रतिक्रिया', text: 'आप क्या कहना चाहेंगे?', praise: 'अच्छा है', issue: 'समस्या है', idea: 'नई सुविधा', optional: 'वैकल्पिक', image: 'स्क्रीनशॉट जोड़ें', imageNote: '30 दिन तक रखा जाता है', remove: 'स्क्रीनशॉट हटाएँ', contact: 'ईमेल या अन्य संपर्क', contactNote: 'वैकल्पिक। केवल आपको जवाब देने के लिए।', signIn: 'Integ.Life से साइन इन करें', anon: 'बिना साइन इन के भेजा जा रहा है।', as: '{name} के नाम से भेजा जाएगा, जवाब के लिए आपके खाते का ईमेल भी साथ जाएगा।', asAnon: 'बिना नाम के भेजें', asMe: '{name} के नाम से भेजें', waiting: 'नई विंडो में साइन इन पूरा करें। आपका लिखा यहीं रहेगा।', blocked: 'ब्राउज़र ने साइन इन विंडो रोक दी। उसे अनुमति दें या बिना साइन इन के भेजें।', send: 'भेजें', sending: 'भेजा जा रहा है…', sent: 'मिल गया, धन्यवाद!', another: 'एक और लिखें', close: 'बंद करें', failed: 'नहीं भेजा जा सका। आपका लिखा यहीं है; फिर कोशिश करें।', busy: 'आपके नेटवर्क से अभी बहुत सी प्रतिक्रियाएँ आई हैं। आपका लिखा यहीं है; कुछ मिनट बाद कोशिश करें।', badImage: 'यह चित्र इस्तेमाल नहीं हो सकता। 12 MB तक का JPEG, PNG या WebP चुनें।', context: 'साथ में भेजा जाएगा: साइट, पेज का पता, टूल या गेम का नाम, भाषा, ब्राउज़र, स्क्रीन का आकार और साइट का संस्करण। पेज में आपने जो डाला, वह नहीं।', empty: 'पहले कुछ लिखें।' },
  ar: { title: 'ملاحظات', text: 'ماذا تودّ أن تقول؟', praise: 'يعمل جيدًا', issue: 'توجد مشكلة', idea: 'ميزة جديدة', optional: 'اختياري', image: 'إرفاق لقطة شاشة', imageNote: 'تُحفظ 30 يومًا', remove: 'إزالة اللقطة', contact: 'البريد الإلكتروني أو وسيلة أخرى', contactNote: 'اختياري، ويُستخدم للرد عليك فقط.', signIn: 'تسجيل الدخول عبر Integ.Life', anon: 'سيُرسل دون تسجيل الدخول.', as: 'سيُرسل باسم {name} مع بريد حسابك كي نتمكن من الرد.', asAnon: 'الإرسال دون اسمي', asMe: 'الإرسال باسم {name}', waiting: 'أكمل تسجيل الدخول في النافذة الجديدة. سيبقى ما كتبته هنا.', blocked: 'حظر المتصفح نافذة تسجيل الدخول. اسمح بها أو أرسل دون تسجيل الدخول.', send: 'إرسال', sending: 'جارٍ الإرسال…', sent: 'وصلت ملاحظتك، شكرًا!', another: 'كتابة ملاحظة أخرى', close: 'إغلاق', failed: 'لم تُرسل. ما كتبته ما زال هنا؛ حاول مرة أخرى.', busy: 'وصلت ملاحظات كثيرة من شبكتك للتو. ما كتبته ما زال هنا؛ حاول بعد بضع دقائق.', badImage: 'لا يمكن استخدام هذه الصورة. اختر JPEG أو PNG أو WebP حتى 12 ميغابايت.', context: 'يُرسل أيضًا: الموقع وعنوان الصفحة واسم الأداة أو اللعبة واللغة والمتصفح وحجم الشاشة وإصدار الموقع. لا يُرسل شيء مما أدخلته في الصفحة.', empty: 'اكتب شيئًا أولًا.' },
  ja: { title: 'フィードバック', text: 'ご意見をお聞かせください', praise: '使いやすい', issue: '問題がある', idea: '新機能がほしい', optional: '任意', image: 'スクリーンショットを添付', imageNote: '30日間保存', remove: 'スクリーンショットを外す', contact: 'メールなどの連絡先', contactNote: '任意。返信のためだけに使います。', signIn: 'Integ.Life でログイン', anon: 'ログインせずに送信します。', as: '{name} さんとして送信します。返信用にアカウントのメールも送られます。', asAnon: '匿名で送る', asMe: '{name} として送る', waiting: '新しいウィンドウでログインしてください。入力内容はここに残ります。', blocked: 'ログイン用ウィンドウがブロックされました。許可するか、ログインせずに送信してください。', send: '送信', sending: '送信中…', sent: '受け取りました。ありがとうございます！', another: 'もう一件書く', close: '閉じる', failed: '送信できませんでした。入力内容は残っています。もう一度お試しください。', busy: 'お使いのネットワークからの送信が集中しています。入力内容は残っています。数分後にお試しください。', badImage: 'この画像は使えません。12 MB までの JPEG、PNG、WebP を選んでください。', context: 'あわせて送信：サイト、ページのアドレス、ツールやゲームの名前、言語、ブラウザ、画面サイズ、サイトのバージョン。ページに入力した内容は送りません。', empty: '先に内容を書いてください。' },
  id: { title: 'Masukan', text: 'Apa yang ingin Anda sampaikan?', praise: 'Berfungsi baik', issue: 'Ada masalah', idea: 'Fitur baru', optional: 'Opsional', image: 'Lampirkan tangkapan layar', imageNote: 'Disimpan 30 hari', remove: 'Hapus tangkapan layar', contact: 'Email atau kontak lain', contactNote: 'Opsional. Hanya untuk membalas Anda.', signIn: 'Masuk dengan Integ.Life', anon: 'Dikirim tanpa masuk.', as: 'Dikirim sebagai {name}, beserta email akun Anda agar kami bisa membalas.', asAnon: 'Kirim tanpa nama saya', asMe: 'Kirim sebagai {name}', waiting: 'Selesaikan proses masuk di jendela baru. Tulisan Anda tetap di sini.', blocked: 'Browser memblokir jendela masuk. Izinkan, atau kirim tanpa masuk.', send: 'Kirim', sending: 'Mengirim…', sent: 'Sudah kami terima, terima kasih!', another: 'Tulis lagi', close: 'Tutup', failed: 'Belum terkirim. Tulisan Anda masih ada; silakan coba lagi.', busy: 'Baru saja ada banyak masukan dari jaringan Anda. Tulisan Anda masih ada; coba lagi beberapa menit lagi.', badImage: 'Gambar ini tidak bisa dipakai. Pilih JPEG, PNG, atau WebP hingga 12 MB.', context: 'Ikut dikirim: situs, alamat halaman, nama alat atau gim, bahasa, browser, ukuran layar, dan versi situs. Isian Anda di halaman tidak dikirim.', empty: 'Tulis sesuatu dulu.' },
  fr: { title: 'Avis', text: 'Que voulez-vous nous dire ?', praise: 'Ça marche bien', issue: 'Un problème', idea: 'Nouvelle fonction', optional: 'Facultatif', image: 'Ajouter une capture', imageNote: 'Conservée 30 jours', remove: 'Retirer la capture', contact: 'E-mail ou autre contact', contactNote: 'Facultatif. Sert uniquement à vous répondre.', signIn: 'Se connecter avec Integ.Life', anon: 'Envoi sans connexion.', as: 'Envoi en tant que {name}, avec l’e-mail de votre compte pour pouvoir vous répondre.', asAnon: 'Envoyer sans mon nom', asMe: 'Envoyer en tant que {name}', waiting: 'Terminez la connexion dans la nouvelle fenêtre. Votre texte reste ici.', blocked: 'Le navigateur a bloqué la fenêtre de connexion. Autorisez-la ou envoyez sans vous connecter.', send: 'Envoyer', sending: 'Envoi…', sent: 'Bien reçu, merci !', another: 'Écrire un autre message', close: 'Fermer', failed: 'Non envoyé. Votre texte est toujours là ; réessayez.', busy: 'Beaucoup d’avis viennent d’arriver depuis votre réseau. Votre texte est toujours là ; réessayez dans quelques minutes.', badImage: 'Cette image ne peut pas être utilisée. Choisissez un JPEG, PNG ou WebP de 12 Mo maximum.', context: 'Également envoyés : le site, l’adresse de la page, le nom de l’outil ou du jeu, la langue, le navigateur, la taille de l’écran et la version du site. Rien de ce que vous avez saisi dans la page.', empty: 'Écrivez d’abord quelque chose.' },
};

const CSS = `
:host{all:initial}
dialog{--bg:#fff;--ink:#1b2330;--dim:#5d6878;--line:#cfd6df;--soft:#f3f5f8;--go:#1d5fd1;--on:#fff;--bad:#b3261e;
box-sizing:border-box;width:min(27rem,calc(100vw - 20px));max-height:calc(100dvh - 20px);overflow:auto;overscroll-behavior:contain;margin:auto;padding:18px;border:1px solid var(--line);border-radius:16px;background:var(--bg);color:var(--ink);font:15px/1.5 system-ui,-apple-system,"PingFang SC","Noto Sans",sans-serif;text-align:start;user-select:text;-webkit-user-select:text;touch-action:manipulation;color-scheme:light;box-shadow:0 18px 60px #0004}
dialog.dark{--bg:#1a2130;--ink:#eef2f8;--dim:#a8b3c4;--line:#3c475b;--soft:#242d3f;--go:#8ab4ff;--on:#0d1523;--bad:#ffb4ab;color-scheme:dark}
dialog::backdrop{background:#0009}
*{box-sizing:border-box}h2{font-size:18px;line-height:1.3;margin:0}p{margin:0}
.top{display:flex;align-items:center;justify-content:space-between;gap:12px;margin-bottom:10px}
button,.file{font:inherit;color:inherit;cursor:pointer;border:1px solid var(--line);border-radius:10px;background:transparent;min-height:44px;padding:0 13px;display:inline-flex;align-items:center;justify-content:center;gap:6px}
button:hover,.file:hover{border-color:var(--dim)}
:focus-visible,.file:focus-within{outline:2px solid var(--go);outline-offset:2px}
.x{border-color:transparent;width:44px;padding:0;margin:-8px;font-size:22px;line-height:1}
.kinds{display:flex;flex-wrap:wrap;gap:8px;margin:0 0 10px;padding:0;border:0}
.kinds button{min-height:40px;padding:0 12px}.kinds button[aria-pressed=true]{background:var(--ink);color:var(--bg);border-color:var(--ink)}
label.for{display:block;font-weight:600;margin-bottom:5px}
textarea,input[type=text]{display:block;width:100%;font:inherit;font-size:16px;color:inherit;background:var(--soft);border:1px solid var(--line);border-radius:10px;padding:10px 12px;margin:0}
textarea{min-height:116px;resize:vertical}::placeholder{color:var(--dim);opacity:1}
.more{display:grid;gap:9px;margin:11px 0}.note{color:var(--dim);font-size:13px}
.row{display:flex;flex-wrap:wrap;align-items:center;gap:6px 10px}
.file{position:relative;overflow:hidden}.file input{position:absolute;inset:0;opacity:0;cursor:pointer;font-size:0}
.shot img{height:64px;max-width:120px;object-fit:cover;border-radius:8px;border:1px solid var(--line)}
.link{border:0;min-height:36px;padding:0 2px;color:var(--go);text-decoration:underline;text-underline-offset:3px;text-align:start}
.send{width:100%;background:var(--go);border-color:var(--go);color:var(--on);font-weight:650;margin-top:11px}
.send:disabled{opacity:.6;cursor:default}
.status:not(:empty){margin-top:9px}.status.bad{color:var(--bad)}
.hp{position:absolute;inset-inline-start:-9999px;width:1px;height:1px;overflow:hidden}
.done{display:grid;gap:14px;justify-items:start}.done p{font-size:17px}
[hidden]{display:none!important}#cn{margin-top:5px}@media print{:host{display:none!important}}`;

const DRAFT = 'integ-feedback:draft';
const keep = { get() { try { return JSON.parse(sessionStorage.getItem(DRAFT)) || {}; } catch { return {}; } }, set(value) { try { value ? sessionStorage.setItem(DRAFT, JSON.stringify(value)) : sessionStorage.removeItem(DRAFT); } catch { /* storage is optional */ } } };
const uuid = () => (crypto.randomUUID ? crypto.randomUUID() : '10000000-1000-4000-8000-100000000000'.replace(/[018]/g, (c) => (+c ^ (crypto.getRandomValues(new Uint8Array(1))[0] & (15 >> (+c / 4)))).toString(16)));
const siteVersion = () => fetch('/build-version.json', { signal: AbortSignal.timeout ? AbortSignal.timeout(4000) : undefined }).then((r) => (r.ok ? r.json() : {})).then((v) => String(v.version || '')).catch(() => '');
/** What is still being written, kept for this page while the panel is closed. */
let unsent = {}, imageCode;

export function show({ api, lang, theme, item, version, onClose, path }) {
  const t = T[lang] || T.en;
  const dark = theme ? theme === 'dark' : (document.documentElement.dataset.integTheme || (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light')) === 'dark';
  const host = document.createElement('div');
  host.setAttribute('data-integ-feedback-panel', '');
  const root = host.attachShadow({ mode: 'open' });
  root.innerHTML = `<style>${CSS}</style><dialog aria-labelledby="t" lang="${lang}" dir="${lang === 'ar' ? 'rtl' : 'ltr'}"${dark ? ' class="dark"' : ''}>
<div class="top"><h2 id="t"></h2><button type="button" class="x" data-id="x">×</button></div>
<form novalidate><div class="kinds" role="group">${KINDS.map((k) => `<button type="button" data-kind="${k}" aria-pressed="false"></button>`).join('')}</div>
<label class="for" for="body"></label><textarea id="body" maxlength="5000" rows="4" aria-describedby="s"></textarea>
<div class="hp" aria-hidden="true"><input type="text" name="website" tabindex="-1" autocomplete="off"></div>
<div class="more"><div><input type="text" id="contact" maxlength="200" autocomplete="off" aria-describedby="cn"><p class="note" id="cn"></p></div>
<div class="row"><label class="file" data-id="pick"><span></span><input type="file" accept="image/jpeg,image/png,image/webp"></label><span class="note" data-id="imageNote"></span><span class="row shot" data-id="shot" hidden><img alt=""><button type="button" class="link" data-id="remove"></button></span></div>
<div><p class="note" data-id="who"></p><button type="button" class="link" data-id="identity"></button></div></div>
<p class="note" data-id="context"></p><button type="submit" class="send"></button><p class="status" id="s" role="status" aria-live="polite"></p></form>
<div class="done" hidden><p tabindex="-1"></p><div class="row"><button type="button" data-id="closeDone"></button><button type="button" class="link" data-id="another"></button></div></div></dialog>`;
  const $ = (selector) => root.querySelector(selector), id = (name) => $(`[data-id=${name}]`);
  const dialog = $('dialog'), form = $('form'), body = $('#body'), contact = $('#contact'), send = $('.send'), status = $('#s'), done = $('.done');
  const draft = { ref: uuid(), text: '', kind: '', contact: '', image: null, ...keep.get(), ...unsent };
  let user = null, anonymous = false, sending = false, popup = null, poll = 0, asked = 0, answered = 0, ended = false;

  $('h2').textContent = t.title; id('x').setAttribute('aria-label', t.close); $('.kinds').setAttribute('aria-label', `${t.title} (${t.optional})`);
  $('label.for').textContent = t.text; contact.placeholder = t.contact; contact.setAttribute('aria-label', `${t.contact} (${t.optional})`); $('#cn').textContent = t.contactNote;
  $('.file span').textContent = t.image; $('.file input').setAttribute('aria-label', `${t.image} (${t.optional})`); id('imageNote').textContent = `${t.optional} · ${t.imageNote}`; id('remove').textContent = t.remove;
  id('context').textContent = t.context; $('.done p').textContent = t.sent; id('closeDone').textContent = t.close; id('another').textContent = t.another;
  for (const button of root.querySelectorAll('[data-kind]')) button.textContent = t[button.dataset.kind];

  const say = (message, bad = false) => { status.textContent = message; status.classList.toggle('bad', bad); };
  const save = () => { draft.text = body.value; draft.contact = contact.value; unsent = { ...draft }; keep.set(draft.text ? { text: draft.text, kind: draft.kind, ref: draft.ref } : null); };
  const paint = () => {
    for (const button of root.querySelectorAll('[data-kind]')) button.setAttribute('aria-pressed', String(button.dataset.kind === draft.kind));
    id('pick').hidden = id('imageNote').hidden = !!draft.image; id('shot').hidden = !draft.image;
    if (draft.image) $('.shot img').src = `data:image/jpeg;base64,${draft.image}`;
    const named = (text) => text.replace('{name}', () => user.name);
    id('who').textContent = user && !anonymous ? named(t.as) : t.anon;
    id('identity').textContent = !user ? t.signIn : anonymous ? named(t.asMe) : t.asAnon;
    send.textContent = sending ? t.sending : t.send; send.disabled = sending;
  };
  body.value = draft.text; contact.value = draft.contact; paint();

  // Sign-in happens in its own window; this page, its game and the text stay as they are. The answer comes from the
  // service, asked when that window reports back, when this one gets the focus again, and every 2 s in between.
  const session = async () => {
    const mine = ++asked;
    try {
      const response = await fetch(`${api}/v1/widget/session`, { credentials: 'include', cache: 'no-store' });
      const data = await response.json();
      if (ended || mine < answered || !response.ok) return;
      answered = mine;
      const before = user;
      user = data.signed_in ? { name: data.name } : null;
      if (user && !before) { stopWaiting(); if (status.textContent === t.waiting) say(''); }
      paint();
    } catch { /* sending without a name still works */ }
  };
  const stopWaiting = () => { clearInterval(poll); poll = 0; popup = null; };
  const signIn = () => {
    const w = 480, h = 680;
    popup = window.open(`${api}/v1/widget/login?lang=${encodeURIComponent(lang)}`, 'integ-feedback-login', `popup,width=${w},height=${h},left=${Math.max(0, screenX + (outerWidth - w) / 2)},top=${Math.max(0, screenY + (outerHeight - h) / 2)}`);
    if (!popup) { say(t.blocked, true); return; }
    say(t.waiting); clearInterval(poll);
    let left = 300;
    poll = setInterval(() => { if (--left < 0) stopWaiting(); else void session(); }, 2000);
  };
  const onMessage = (event) => { if (event.origin === api && event.data === 'integ-feedback:signed-in') void session(); };
  const onFocus = () => { if (poll) void session(); };
  window.addEventListener('message', onMessage); window.addEventListener('focus', onFocus);

  id('identity').addEventListener('click', () => { if (!user) signIn(); else { anonymous = !anonymous; paint(); } });
  $('.kinds').addEventListener('click', (event) => { const kind = event.target.closest('[data-kind]')?.dataset.kind; if (!kind) return; draft.kind = draft.kind === kind ? '' : kind; save(); paint(); });
  body.addEventListener('input', save); contact.addEventListener('input', save);
  $('.file input').addEventListener('change', async (event) => {
    const input = event.target, file = input.files[0];
    if (!file) return;
    say('');
    try { imageCode ||= import(`${api}/v1/feedback/client.js?v=20261223`); draft.image = (await (await imageCode).prepareFeedbackImage(file)).base64; save(); } catch { imageCode = undefined; say(t.badImage, true); }
    input.value = ''; paint();
  });
  id('remove').addEventListener('click', () => { draft.image = null; save(); paint(); $('.file input').focus(); });

  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    if (sending) return;
    save();
    if (!draft.text.trim()) { say(t.empty, true); body.focus(); return; }
    sending = true; say(''); paint();
    const abort = new AbortController(), timer = setTimeout(() => abort.abort(), 40000);
    try {
      const response = await fetch(`${api}/v1/widget/feedback`, {
        method: 'POST', credentials: 'include', signal: abort.signal, headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ ref: draft.ref, kind: draft.kind, text: draft.text, contact: draft.contact, image: draft.image || '', anonymous: anonymous || !user,
          path: path || location.pathname, item: item || document.title.slice(0, 120), lang, screen: `${innerWidth}x${innerHeight}@${Math.round((devicePixelRatio || 1) * 100) / 100}`, version: version || await siteVersion(), website: $('[name=website]').value }),
      });
      if (!response.ok) throw Object.assign(new Error('refused'), { status: response.status });
      unsent = {}; keep.set(null);
      Object.assign(draft, { ref: uuid(), text: '', kind: '', image: null }); // the contact stays for the next one
      body.value = ''; form.hidden = true; done.hidden = false; $('.done p').focus();
    } catch (error) { say(error.status === 429 ? t.busy : t.failed, true); }
    clearTimeout(timer); sending = false; paint();
  });
  id('another').addEventListener('click', () => { done.hidden = true; form.hidden = false; say(''); body.focus(); });

  const close = () => dialog.close();
  id('x').addEventListener('click', close); id('closeDone').addEventListener('click', close);
  dialog.addEventListener('click', (event) => { if (event.target === dialog) { const r = dialog.getBoundingClientRect(); if (event.clientX < r.left || event.clientX > r.right || event.clientY < r.top || event.clientY > r.bottom) close(); } });
  const end = () => { if (ended) return; ended = true; stopWaiting(); window.removeEventListener('message', onMessage); window.removeEventListener('focus', onFocus); host.remove(); onClose(); };
  dialog.addEventListener('close', end);
  // Nothing done in the panel reaches the page's own handlers.
  for (const type of ['pointerdown', 'pointermove', 'pointerup', 'pointercancel', 'mousedown', 'mousemove', 'mouseup', 'touchstart', 'touchmove', 'touchend', 'touchcancel', 'click', 'dblclick', 'contextmenu', 'wheel', 'keydown', 'keypress', 'keyup', 'input', 'change', 'paste', 'copy', 'cut', 'dragover', 'drop']) host.addEventListener(type, (event) => event.stopPropagation());
  document.body.append(host);
  try { dialog.showModal(); } catch (error) { host.remove(); window.removeEventListener('message', onMessage); window.removeEventListener('focus', onFocus); throw error; }
  body.focus();
  void session();
}
