// Subscription notifications: Telegram (Bot API) + email (SMTP).
// Telegram can only message a chat id, not a username. When a user gives a
// Telegram username, we record the notification as `pending_link` until the
// user messages the bot once; then the bot's getUpdates resolves the username
// to a chat id and later notifications go through.
const nodemailer = require('nodemailer');
const { db, getSetting, envOrSetting } = require('./db');

function tgToken() {
  return envOrSetting('TG_BOT_TOKEN', 'tg_bot_token', '');
}

function smtpConfig() {
  const host = envOrSetting('SMTP_HOST', 'smtp_host', '');
  if (!host) return null;
  return {
    host,
    port: Number(envOrSetting('SMTP_PORT', 'smtp_port', 587)),
    secure: String(envOrSetting('SMTP_SECURE', 'smtp_secure', 'false')) === 'true',
    auth: envOrSetting('SMTP_USER', 'smtp_user', '')
      ? { user: envOrSetting('SMTP_USER', 'smtp_user', ''), pass: envOrSetting('SMTP_PASS', 'smtp_pass', '') }
      : undefined,
    from: envOrSetting('SMTP_FROM', 'smtp_from', 'noreply@example.com'),
  };
}

async function resolveTgChatId(username) {
  const token = tgToken();
  if (!token || !username) return null;
  try {
    const res = await fetch(`https://api.telegram.org/bot${token}/getUpdates?limit=100`, {
      signal: AbortSignal.timeout(10000),
    });
    const data = await res.json();
    if (!data.ok) return null;
    const clean = username.replace(/^@/, '').toLowerCase();
    for (const u of (data.result || []).reverse()) {
      const from = u.message?.from || u.my_chat_member?.from;
      if (from && (from.username || '').toLowerCase() === clean) {
        return String(from.id);
      }
    }
    return null;
  } catch { return null; }
}

async function sendTelegram(chatId, text) {
  const token = tgToken();
  const res = await fetch(`https://api.telegram.org/bot${token}/sendMessage`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ chat_id: chatId, text }),
    signal: AbortSignal.timeout(10000),
  });
  const data = await res.json().catch(() => ({}));
  if (!data.ok) throw new Error(data.description || 'Telegram send failed');
}

async function sendEmail(to, subject, text) {
  const cfg = smtpConfig();
  const transporter = nodemailer.createTransport({
    host: cfg.host, port: cfg.port, secure: cfg.secure, auth: cfg.auth,
  });
  await transporter.sendMail({ from: cfg.from, to, subject, text });
}

// Notify one subscriber that a product is back in stock.
// Returns a list of {channel, status} outcomes (also stored in notifications).
async function notifySubscriber(user, product) {
  const outcomes = [];
  const productUrl = `${process.env.PUBLIC_URL || ''}/#/product/${product.id}`;
  const text = `✅ Back in stock: ${product.name} (${product.provider_name || ''})\n` +
    `${product.cpu || '?'} CPU · ${product.ram_mb ? Math.round(product.ram_mb / 102.4) / 10 + 'GB' : '?'} RAM · ` +
    `${product.price_month ? '$' + product.price_month + '/mo' : ''}${product.price_year ? ' $' + product.price_year + '/yr' : ''}\n${productUrl}`;
  const ins = db.prepare(`INSERT INTO notifications(user_id, product_id, channel, status, message)
    VALUES (?, ?, ?, ?, ?)`);

  if (user.telegram_username) {
    let chatId = user.tg_chat_id;
    if (!chatId) {
      chatId = await resolveTgChatId(user.telegram_username);
      if (chatId) db.prepare('UPDATE users SET tg_chat_id = ? WHERE id = ?').run(chatId, user.id);
    }
    if (!tgToken()) {
      outcomes.push({ channel: 'telegram', status: 'pending_config' });
      ins.run(user.id, product.id, 'telegram', 'pending_config', 'Telegram Bot Token not configured.');
    } else if (!chatId) {
      outcomes.push({ channel: 'telegram', status: 'pending_link' });
      ins.run(user.id, product.id, 'telegram', 'pending_link',
        `Please message the bot once so it can reach @${user.telegram_username.replace(/^@/, '')}.`);
    } else {
      try {
        await sendTelegram(chatId, text);
        outcomes.push({ channel: 'telegram', status: 'sent' });
        ins.run(user.id, product.id, 'telegram', 'sent', text);
      } catch (e) {
        outcomes.push({ channel: 'telegram', status: 'failed' });
        ins.run(user.id, product.id, 'telegram', 'failed', String(e.message || e));
      }
    }
  }
  if (user.email) {
    if (!smtpConfig()) {
      outcomes.push({ channel: 'email', status: 'pending_config' });
      ins.run(user.id, product.id, 'email', 'pending_config', 'SMTP not configured.');
    } else {
      try {
        await sendEmail(user.email, `Back in stock: ${product.name}`, text);
        outcomes.push({ channel: 'email', status: 'sent' });
        ins.run(user.id, product.id, 'email', 'sent', text);
      } catch (e) {
        outcomes.push({ channel: 'email', status: 'failed' });
        ins.run(user.id, product.id, 'email', 'failed', String(e.message || e));
      }
    }
  }
  return outcomes;
}

module.exports = { notifySubscriber, tgToken, smtpConfig, resolveTgChatId };
