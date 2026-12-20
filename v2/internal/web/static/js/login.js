(function () {
  const { api, checkPasswordRules } = window.OTIC;

  const loginCard = document.getElementById("loginCard");
  const changePwCard = document.getElementById("changePwCard");
  const loginForm = document.getElementById("loginForm");
  const loginError = document.getElementById("loginError");
  const changePwForm = document.getElementById("changePwForm");
  const pwError = document.getElementById("pwError");
  const newPwInput = document.getElementById("newPw");
  const confirmPwInput = document.getElementById("confirmPw");

  let policy = { minLen: 10, strictSymbols: false };

  function shake(el) {
    el.classList.remove("shake");
    void el.offsetWidth;
    el.classList.add("shake");
  }

  function updatePolicyUI() {
    const r = checkPasswordRules(newPwInput.value, policy.minLen, policy.strictSymbols);
    document.getElementById("rLen").textContent = `Mínimo ${policy.minLen} caracteres`;
    document.getElementById("rLen").classList.toggle("ok", r.len);
    document.getElementById("rUpper").classList.toggle("ok", r.upper);
    document.getElementById("rLower").classList.toggle("ok", r.lower);
    document.getElementById("rDigit").classList.toggle("ok", r.digit);
    document.getElementById("rSpecial").textContent = policy.strictSymbols
      ? "Al menos un carácter especial (. * / - +)"
      : "Al menos un carácter especial (ej: . * / - + u otros)";
    document.getElementById("rSpecial").classList.toggle("ok", r.special);
    document.getElementById("rCharset").classList.toggle("ok", r.charset);
  }

  async function showChangePasswordFlow() {
    try {
      const me = await api("/api/auth/me");
      policy.minLen = me.password_min_length || 10;
      policy.strictSymbols = Boolean(me.strict_password_symbols);
    } catch (_) {}
    updatePolicyUI();
    loginCard.classList.add("hidden");
    changePwCard.classList.remove("hidden");
    newPwInput.focus();
  }

  // Si ya hay sesión activa válida, ir al panel o pedir cambio de clave
  (async function checkExistingSession() {
    try {
      const me = await api("/api/auth/me");
      if (me.debe_cambiar_clave) {
        policy.minLen = me.password_min_length || 10;
        policy.strictSymbols = Boolean(me.strict_password_symbols);
        updatePolicyUI();
        loginCard.classList.add("hidden");
        changePwCard.classList.remove("hidden");
      } else {
        window.location.href = "panel-admin.html";
      }
    } catch (_) {
      // No autenticado — permanece en login
    }
  })();

  loginForm.addEventListener("submit", async (e) => {
    e.preventDefault();
    loginError.textContent = "";
    const usuario = document.getElementById("usuario").value.trim();
    const password = document.getElementById("password").value;
    if (!usuario || !password) {
      loginError.textContent = "Todos los campos son obligatorios.";
      shake(loginCard);
      return;
    }

    const btn = document.getElementById("loginBtn");
    btn.disabled = true;
    try {
      const data = await api("/api/auth/login", {
        method: "POST",
        json: { usuario, password }
      });
      if (data.debe_cambiar_clave) {
        await showChangePasswordFlow();
      } else {
        window.location.href = "panel-admin.html";
      }
    } catch (err) {
      loginError.textContent = err.message || "Credenciales incorrectas.";
      shake(loginCard);
    } finally {
      btn.disabled = false;
    }
  });

  newPwInput.addEventListener("input", updatePolicyUI);

  changePwForm.addEventListener("submit", async (e) => {
    e.preventDefault();
    pwError.textContent = "";
    const nueva = newPwInput.value;
    const confirm = confirmPwInput.value;
    if (nueva !== confirm) {
      pwError.textContent = "Las contraseñas no coinciden.";
      return;
    }
    const btn = document.getElementById("savePwBtn");
    btn.disabled = true;
    try {
      await api("/api/auth/cambiar-clave", {
        method: "POST",
        json: { password_nueva: nueva }
      });
      window.location.href = "panel-admin.html";
    } catch (err) {
      pwError.textContent = err.message || "No se pudo actualizar la contraseña.";
    } finally {
      btn.disabled = false;
    }
  });

  document.getElementById("cancelPwBtn").addEventListener("click", async () => {
    try { await api("/api/auth/logout", { method: "POST" }); } catch (_) {}
    window.location.href = "index.html";
  });
})();
