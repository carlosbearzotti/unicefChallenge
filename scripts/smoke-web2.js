// Smoke test da camada Web2 (Plataforma) em Node: valida os renders por papel
// (Diretor/Professor/Aluno) e a extração de erro estruturado (campo code).
// Usa fetch mockado — não requer backend nem navegador.
global.window = global;
global.localStorage = (() => {
  const m = {};
  return {
    getItem: (k) => (k in m ? m[k] : null),
    setItem: (k, v) => (m[k] = String(v)),
    removeItem: (k) => delete m[k],
  };
})();

function fakeEl() {
  const classes = new Set();
  return {
    innerHTML: "",
    textContent: "",
    value: "",
    dataset: {},
    disabled: false,
    classList: {
      add: (name) => classes.add(name),
      remove: (name) => classes.delete(name),
      contains: (name) => classes.has(name),
      toggle: (name, force) => (force === false ? classes.delete(name) : classes.add(name)),
    },
    style: {},
    appendChild() {},
    reset() {},
    addEventListener() {},
    querySelector() {
      return fakeEl();
    },
    querySelectorAll() {
      return [];
    },
    closest() {
      return null;
    },
  };
}
const els = {};
global.document = {
  getElementById: (id) => (els[id] = els[id] || fakeEl()),
  querySelector: () => fakeEl(),
  querySelectorAll: () => [],
  createElement: () => fakeEl(),
  head: fakeEl(),
};
global.requestAnimationFrame = (f) => setTimeout(f, 0);

// ---------- fetch mockado ----------
const routes = {};
const mocks = {
  "/health": { ok: true, onchainReady: true, bootstrapOpen: false },
  student: {
    "/api/me/dashboard": {
      metrics: { current_xp_points: 120, tokens_rewarded_balance: "50.00000000", season: 2 },
      position: 3,
      ranking_total: 12,
      achievements: [
        {
          title: "Prova de Algebra",
          xp_awarded: 100,
          course_title: "Matematica",
          registered_at: "2026-01-01T00:00:00Z",
        },
        {
          title: "Leitura",
          xp_awarded: 20,
          course_title: "",
          registered_at: "2026-01-02T00:00:00Z",
        },
      ],
      wallet_address: "0x123",
      is_verified_onchain: true,
    },
    "/api/me/rewards": [
      {
        season: 1,
        closed_at: "2026-01-05T00:00:00Z",
        amount: "50.00000000",
        is_withdrawn: false,
        withdrawn_tx: "",
      },
    ],
    "/api/me/onchain-balance": { balance: "10.00000000", wallet: "0x123" },
  },
  teacher: {
    "/api/students": [{ id: "u1", name: "Aluno A", email: "a@x" }],
    "/api/courses": [{ id: "c1", title: "Matematica", description: "" }],
    "/api/achievements": [
      {
        title: "Prova de Algebra",
        xp_awarded: 100,
        course_title: "Matematica",
        registered_at: "2026-01-01T00:00:00Z",
      },
    ],
  },
  director: {
    "/api/courses": [{ id: "c1", title: "Matematica", description: "turma" }],
    "/api/users": [
      { id: "u1", name: "Aluno A", identity_contract: "0xID", is_verified_onchain: true },
    ],
    "/api/ranking": { ranking: [{ user_id: "u1", name: "Aluno A", xp: 120, position: 1 }] },
  },
};
function setRole(role) {
  Object.keys(routes).forEach((k) => delete routes[k]);
  Object.assign(routes, mocks["/health"] ? { "/health": mocks["/health"] } : {}, mocks[role] || {});
}
global.fetch = async (url, opts) => {
  const path = new URL(String(url), "http://mock.local").pathname;
  const hit = routes[path];
  const status = hit ? 200 : 404;
  return {
    ok: status >= 200 && status < 300,
    status,
    json: async () => (hit !== undefined ? hit : { error: "nao encontrado" }),
  };
};

await import("../frontend/app.js");

const assert = (cond, msg) => {
  if (!cond) {
    console.error("FALHOU:", msg);
    process.exitCode = 1;
  } else console.log("OK:", msg);
};
const wait = () => new Promise((r) => setTimeout(r, 20));
const web2 = global.__educa.web2;

// ---------- aluno ----------
setRole("student");
localStorage.setItem("educachain_web2_token", "tok-student");
localStorage.setItem(
  "educachain_web2_user",
  JSON.stringify({ name: "Aluno", email: "a@x", role: "STUDENT", token: "tok-student" })
);
await web2.refresh();
await wait();
assert(els["web2Xp"].textContent === "120", "painel aluno: XP renderizado");
assert(String(els["web2XpPosition"].textContent).includes("3"), "painel aluno: posicao no ranking");
assert(
  String(els["web2Balance"].textContent).includes("50"),
  "painel aluno: saldo pendente 50 EDU"
);
assert(els["web2Withdraw"].disabled === false, "painel aluno: botao resgatar habilitado com saldo");
assert(
  String(els["web2AchievementsCards"].innerHTML).includes("Prova de Algebra"),
  "painel aluno: conquistas renderizadas"
);
assert(
  String(els["web2RewardsList"].innerHTML).includes("Ciclo 1"),
  "painel aluno: historico de premios"
);
assert(String(els["web2OnchainBalance"].textContent).includes("10"), "painel aluno: saldo onchain");
assert(String(els["tabBar"].innerHTML).includes("Meu painel"), "aluno: abas dirigidas por papel");
assert(
  (els["tabBar"].innerHTML.match(/class="tab active"/g) || []).length === 1,
  "aluno: exatamente uma aba ativa"
);

// ---------- professor ----------
setRole("teacher");
localStorage.setItem(
  "educachain_web2_user",
  JSON.stringify({ name: "Professor", email: "p@x", role: "TEACHER", token: "tok-teacher" })
);
await web2.refresh();
await wait();
assert(String(els["web2AchStudent"].innerHTML).includes("Aluno A"), "professor: select de alunos");
assert(
  String(els["web2AchCourse"].innerHTML).includes("Matematica"),
  "professor: select de turmas"
);
assert(
  String(els["web2TeacherAchievements"].innerHTML).includes("Prova de Algebra"),
  "professor: historico de conquistas"
);
assert(
  String(els["tabBar"].innerHTML).includes("Conquistas"),
  "professor: abas dirigidas por papel"
);
assert(
  (els["tabBar"].innerHTML.match(/class="tab active"/g) || []).length === 1,
  "professor: exatamente uma aba ativa"
);

// ---------- diretor ----------
setRole("director");
localStorage.setItem(
  "educachain_web2_user",
  JSON.stringify({ name: "Diretoria", email: "d@x", role: "DIRECTOR", token: "tok-director" })
);
await web2.refresh();
await wait();
assert(
  String(els["web2DirectorCourses"].innerHTML).includes("Matematica"),
  "diretor: lista de turmas"
);
assert(
  String(els["web2IdentityList"].innerHTML).includes("verificado"),
  "diretor: identidades listadas"
);
assert(String(els["web2RankingList"].innerHTML).includes("Aluno A"), "diretor: ranking de XP");
assert(
  String(els["tabBar"].innerHTML).includes("Auditoria"),
  "diretor: auditoria exclusiva na navegação"
);
assert(
  (els["tabBar"].innerHTML.match(/class="tab active"/g) || []).length === 1,
  "diretor: exatamente uma aba ativa"
);

// ---------- erro estruturado (campo code) ----------
setRole("student");
routes["/api/me/withdraw"] = {
  status: 403,
  body: { error: "identidade nao registrada", code: "IDENTITY_NOT_REGISTERED" },
};
routes["/api/me/withdraw"].status = 403;
const mockedFetch = global.fetch;
global.fetch = async (url, opts) => {
  const path = new URL(String(url), "http://mock.local").pathname;
  const hit = routes[path];
  const status = hit && typeof hit === "object" && "status" in hit ? hit.status : 200;
  const body = hit && typeof hit === "object" && "body" in hit ? hit.body : hit;
  return { ok: status >= 200 && status < 300, status, json: async () => body };
};
let withdrawErr = null;
try {
  await web2.api.withdraw();
} catch (e) {
  withdrawErr = e.message;
}
global.fetch = mockedFetch;
assert(
  withdrawErr === "identidade nao registrada",
  "erro estruturado: mensagem TREX propagada no erro"
);

// ---------- backend offline ----------
// Com sessão logada, a falha do backend vira toast (overlay só pré-login).
els["backendOffline"].classList.add("hidden"); // limpa overlay exibido no boot
delete routes["/health"];
await web2.health();
assert(
  els["backendOffline"].classList.contains("hidden"),
  "offline logado: overlay não cobre sessão ativa (toast no lugar)"
);
localStorage.removeItem("educachain_web2_user");
await web2.health();
assert(
  !els["backendOffline"].classList.contains("hidden"),
  "offline sem sessão: tela de backend indisponível"
);

// ---------- 401 encerra a sessão ----------
global.fetch = async () => ({
  ok: false,
  status: 401,
  json: async () => ({ error: "token invalido" }),
});
try {
  await web2.api.withdraw();
} catch (e) {
  // esperado
}
assert(
  localStorage.getItem("educachain_web2_token") === null,
  "401: sessão removida e login reaberto"
);
