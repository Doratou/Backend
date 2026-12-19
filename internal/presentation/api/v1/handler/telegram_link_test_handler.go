package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

const telegramLinkTestHTML = `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Doratou - Telegram Link Testbench</title>
    <style>
        * { box-sizing: border-box; margin: 0; padding: 0; font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; }
        body { background: #f0f2f5; color: #1a1a1a; display: flex; justify-content: center; align-items: center; min-height: 100vh; padding: 20px; }
        .card { background: #fff; border-radius: 12px; box-shadow: 0 4px 20px rgba(0,0,0,0.08); width: 100%; max-width: 680px; padding: 28px; }
        .badge { display: inline-block; padding: 4px 10px; border-radius: 4px; font-size: 12px; font-weight: 600; background: #e8f0fe; color: #1a73e8; margin-bottom: 10px; }
        h1 { font-size: 22px; font-weight: 700; margin-bottom: 8px; }
        p.subtitle { color: #555; font-size: 13px; margin-bottom: 20px; line-height: 1.6; }
        label { display: block; font-size: 13px; font-weight: 600; margin-bottom: 6px; color: #333; }
        .input-group { display: flex; gap: 8px; margin-bottom: 14px; }
        input[type="text"] {
            flex: 1; padding: 10px 12px; border: 1px solid #d0d7de; border-radius: 6px; font-size: 13px;
            font-family: monospace; outline: none;
        }
        input[type="text"]:focus { border-color: #1a73e8; box-shadow: 0 0 0 3px rgba(26,115,232,0.18); }
        button { padding: 10px 14px; border-radius: 6px; border: none; font-size: 13px; font-weight: 600; cursor: pointer; transition: 0.15s; }
        .btn-primary { background: #1a73e8; color: #fff; }
        .btn-primary:hover { background: #1557b0; }
        .btn-secondary { background: #eef2f6; color: #1f2937; }
        .btn-secondary:hover { background: #e2e8f0; }
        .btn-danger { background: #dc2626; color: #fff; }
        .btn-danger:hover { background: #b91c1c; }
        .methods { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; margin: 10px 0 18px; }
        .method-card {
            border: 2px solid #e5e7eb; border-radius: 10px; padding: 14px; cursor: pointer; transition: 0.15s;
        }
        .method-card.active { border-color: #1a73e8; background: #f5f9ff; }
        .method-card input { margin-right: 6px; }
        .method-title { font-weight: 700; font-size: 14px; margin-bottom: 4px; }
        .method-desc { font-size: 12px; color: #666; line-height: 1.5; }
        .result-box {
            display: none; background: #f8fafc; border: 1px solid #cbd5e1; border-radius: 10px;
            padding: 16px; margin-bottom: 16px;
        }
        .result-box.visible { display: block; }
        .deep-link-btn {
            display: inline-block; width: 100%; text-align: center; padding: 12px 16px; border-radius: 8px;
            background: #229ED9; color: #fff; text-decoration: none; font-weight: 700; font-size: 14px; margin-top: 10px;
        }
        .deep-link-btn:hover { background: #1b87ba; }
        .code-row {
            display: flex; align-items: center; justify-content: space-between; gap: 8px;
            background: #1e1e2e; color: #a6e3a1; padding: 10px 12px; border-radius: 6px; font-family: monospace; margin-top: 10px;
        }
        .meta { font-size: 12px; color: #475569; margin-top: 8px; }
        pre {
            background: #1e1e2e; color: #cdd6f4; padding: 14px; border-radius: 8px;
            font-size: 12px; overflow-x: auto; max-height: 220px; white-space: pre-wrap; word-break: break-all;
        }
    </style>
</head>
<body>
    <div class="card">
        <span class="badge">Dev Testbench</span>
        <h1>Doratou Telegram Account Linking</h1>
        <p class="subtitle">Paste a user's JWT <code>access_token</code>, choose a linking method, and generate a one-time OTP code to assemble either a clickable Telegram deep link or a manual <code>/link</code> command.</p>

        <label for="tokenInput">Bearer Access Token</label>
        <div class="input-group">
            <input type="text" id="tokenInput" placeholder="Paste JWT access_token here..." />
            <button class="btn-secondary" onclick="checkStatus()">Check Status</button>
            <button class="btn-danger" onclick="unlinkTelegram()">Unlink</button>
        </div>

        <label>Which linking method do you want to use?</label>
        <div class="methods">
            <div class="method-card active" id="cardDeep" onclick="selectMethod('deeplink')">
                <div class="method-title"><input type="radio" name="linkMethod" value="deeplink" checked /> 1. Deep Link</div>
                <div class="method-desc">Generate <code>t.me/&lt;bot&gt;?start=OTP</code> and open Telegram directly.</div>
            </div>
            <div class="method-card" id="cardOtp" onclick="selectMethod('otp')">
                <div class="method-title"><input type="radio" name="linkMethod" value="otp" /> 2. Manual <code>/link</code> Command</div>
                <div class="method-desc">Fallback when deep links are blocked; send <code>/link &lt;otp&gt;</code> in bot chat.</div>
            </div>
        </div>

        <button class="btn-primary" style="width: 100%; margin-bottom: 16px;" onclick="generateLink()">Generate OTP &amp; Prepare Link</button>

        <div class="result-box" id="resultBox"></div>

        <label>Raw API Output</label>
        <pre id="output">Output will appear here...</pre>
    </div>

    <script>
        let selectedMethod = 'deeplink';
        let countdownTimer = null;

        function selectMethod(method) {
            selectedMethod = method;
            document.getElementById('cardDeep').classList.toggle('active', method === 'deeplink');
            document.getElementById('cardOtp').classList.toggle('active', method === 'otp');
            document.querySelector('input[value="' + method + '"]').checked = true;
        }

        function authHeaders() {
            const token = document.getElementById('tokenInput').value.trim();
            if (!token) {
                throw new Error('Please enter a Bearer access_token first.');
            }
            return { 'Authorization': 'Bearer ' + token, 'Content-Type': 'application/json' };
        }

        function startCountdown(expiresAt) {
            if (countdownTimer) clearInterval(countdownTimer);
            const target = new Date(expiresAt).getTime();
            const update = () => {
                const diff = Math.max(0, Math.floor((target - Date.now()) / 1000));
                const el = document.getElementById('ttlLabel');
                if (el) el.textContent = diff > 0 ? ('Expires in: ' + diff + 's') : 'Code expired; generate a new one.';
                if (diff <= 0 && countdownTimer) clearInterval(countdownTimer);
            };
            update();
            countdownTimer = setInterval(update, 1000);
        }

        async function checkStatus() {
            const out = document.getElementById('output');
            try {
                const res = await fetch('/api/v1/users/me/telegram', { headers: authHeaders() });
                out.textContent = JSON.stringify(await res.json(), null, 2);
            } catch (err) {
                out.textContent = err.message;
            }
        }

        async function unlinkTelegram() {
            const out = document.getElementById('output');
            try {
                const res = await fetch('/api/v1/users/me/telegram', { method: 'DELETE', headers: authHeaders() });
                out.textContent = JSON.stringify(await res.json(), null, 2);
                document.getElementById('resultBox').classList.remove('visible');
            } catch (err) {
                out.textContent = err.message;
            }
        }

        async function generateLink() {
            const out = document.getElementById('output');
            const box = document.getElementById('resultBox');
            try {
                const res = await fetch('/api/v1/users/me/telegram/link-token', { method: 'POST', headers: authHeaders() });
                const body = await res.json();
                out.textContent = JSON.stringify(body, null, 2);
                if (!res.ok || !body.data) {
                    box.classList.remove('visible');
                    return;
                }
                const d = body.data;
                const deepLink = d.deep_link || (d.bot_username ? ('https://t.me/' + d.bot_username + '?start=' + encodeURIComponent(d.otp_code)) : '');
                if (selectedMethod === 'deeplink' && deepLink) {
                    box.innerHTML =
                        '<div><strong>Clickable Deep Link Ready:</strong></div>' +
                        '<a class="deep-link-btn" href="' + deepLink + '" target="_blank" rel="noopener noreferrer">Open Telegram &amp; Link Account (' + d.otp_code + ')</a>' +
                        '<div class="meta">URL: <code>' + deepLink + '</code></div>' +
                        '<div class="meta" id="ttlLabel"></div>';
                } else {
                    const cmd = d.manual_command || ('/link ' + d.otp_code);
                    box.innerHTML =
                        '<div><strong>Send this command to the Telegram bot:</strong></div>' +
                        '<div class="code-row"><span>' + cmd + '</span><button class="btn-secondary" onclick="navigator.clipboard.writeText(\'' + cmd + '\')">Copy</button></div>' +
                        '<div class="meta">OTP Code: <code>' + d.otp_code + '</code> (also works without space: <code>/link' + d.otp_code + '</code>)</div>' +
                        '<div class="meta" id="ttlLabel"></div>';
                }
                box.classList.add('visible');
                startCountdown(d.expires_at);
            } catch (err) {
                out.textContent = err.message;
            }
        }
    </script>
</body>
</html>`

// TelegramLinkTestUI serves a lightweight HTML testbench for Telegram account linking flows.
func TelegramLinkTestUI(c *gin.Context) {
	c.Header("Content-Type", "text/html; charset=utf-8")
	c.String(http.StatusOK, telegramLinkTestHTML)
}
