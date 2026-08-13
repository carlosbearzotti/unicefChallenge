// Smoke test do frontend (demo) em Node: valida init + render + ações principais
// espelhando o contrato (token EDU, identidade/anti-sybil, janelas e due process).
global.window = global;
global.__APP_DEMO = true;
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
  const el = {
    innerHTML: "",
    textContent: "",
    value: "",
    dataset: {},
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
    closest() {
      return null;
    },
  };
  return el;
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

await import("../frontend/app.js");

setTimeout(async () => {
  const state = JSON.parse(localStorage.getItem("educachain_demo_v1"));
  const assert = (cond, msg) => {
    if (!cond) {
      console.error("FALHOU:", msg);
      process.exitCode = 1;
    } else console.log("OK:", msg);
  };
  assert(state, "estado seed criado");
  assert(els.loginGate.classList.contains("hidden"), "demo: login gate oculto após boot");
  assert(state.version === 4, "versão do estado atualizada");
  assert(Object.keys(state.schools).length === 1, "escola cadastrada no seed");
  assert(Object.keys(state.teachers).length === 2, "2 professores cadastrados no seed");
  assert(Object.keys(state.students).length === 5, "5 alunos registrados no seed");
  assert(state.modules.length === 6, "6 módulos criados");
  assert(state.assessments.length === 5, "5 avaliações seed");
  assert(
    state.completed["0x4444444444444444444444444444444444444444"],
    "aluno A concluiu módulo 1"
  );
  assert(state.completed["0x5555555555555555555555555555555555555555"], "aluno B concluiu módulos");
  assert(
    BigInt(state.edu["0x5555555555555555555555555555555555555555"]) > 0n,
    "aluno B tem saldo EDU"
  );
  assert(Object.keys(state.certificateMeta).length === 10, "10 certificados emitidos");
  assert(state.ledger.length > 0, "ledger populado");
  assert(Array.isArray(state.audit) && state.audit.length >= 4, "auditoria seed populada");
  assert(state.bonusPerCompletion === "2000000000000000000", "bônus de qualidade configurado");
  assert(
    state.ledger.some((l) => l.type === "EDU transferido"),
    "seed: transferência de EDU no ledger"
  );

  const H = window.__educa;
  const { api, ADDRS, setCurrent } = H;

  // estados de certificado pré-semeados para teste
  assert(
    (await api.getCertificateStatus(ADDRS.studentD, 5)) === 3,
    "seed: certificado D/#5 em APELO (3)"
  );
  assert(
    (await api.getCertificateStatus(ADDRS.studentE, 5)) === 2,
    "seed: certificado E/#5 REVOGADO (2)"
  );
  assert(
    (await api.getCertificateStatus(ADDRS.studentE, 6)) === 4,
    "seed: certificado E/#6 EXPIRADO (4)"
  );
  assert(
    (await api.getCertificateStatus(ADDRS.studentA, 1)) === 1,
    "seed: certificado A/#1 ATIVO (1)"
  );

  // ---- fluxo de ações (mesma semântica do contrato) ----
  try {
    // permissões: aluno tentando cadastrar escola -> deve falhar
    setCurrent(ADDRS.studentA);
    let fail = false;
    try {
      await api.addSchool("0xAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA");
    } catch (e) {
      fail = /plataforma/.test(e.message);
    }
    assert(fail, "aluno não pode cadastrar escola (permissão)");

    setCurrent(ADDRS.owner);
    await api.addSchool("0xAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA");
    assert(Object.keys(H.getState().schools).length === 2, "plataforma cadastra escola");

    // aluno sem permissão de escola não registra professor
    setCurrent(ADDRS.studentB);
    fail = false;
    try {
      await api.registerTeacher("0x7777777777777777777777777777777777777777");
    } catch (e) {
      fail = /escolas/.test(e.message);
    }
    assert(fail, "aluno não pode registrar professor (permissão)");

    setCurrent(ADDRS.school);
    await api.registerTeacher("0x7777777777777777777777777777777777777777");
    assert(
      !!H.getState().teachers["0x7777777777777777777777777777777777777777"],
      "escola registra professor"
    );

    await api.createModule("Ciências e Natureza", "0x7777777777777777777777777777777777777777");
    assert(H.getState().modules.length === 7, "escola cria módulo");
    assert(H.getState().modules[6].id === 7, "módulo id 7");

    // ---- identidade / anti-sybil ----
    // aluno não registrado não participa
    setCurrent("0x9999999999999999999999999999999999999999");
    fail = false;
    try {
      await api.enroll(3);
    } catch (e) {
      fail = /não registrado/.test(e.message);
    }
    assert(fail, "aluno não registrado não pode matricular");

    setCurrent(ADDRS.owner);
    await api.registerStudent("0x8888888888888888888888888888888888888888", ADDRS.school);
    assert(
      !!H.getState().students["0x8888888888888888888888888888888888888888"],
      "aluno registrado sob responsável conhecido"
    );

    // responsável desconhecido
    fail = false;
    try {
      await api.registerStudent(
        "0x9999999999999999999999999999999999999999",
        "0xEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEE"
      );
    } catch (e) {
      fail = /conhecido/.test(e.message);
    }
    assert(fail, "responsável desconhecido é rejeitado");

    // anti-sybil: professor (responsável) já tem 3 alunos no seed
    fail = false;
    try {
      await api.registerStudent("0x9999999999999999999999999999999999999999", ADDRS.teacher);
    } catch (e) {
      fail = /anti-sybil|Limite/.test(e.message);
    }
    assert(fail, "limite de alunos por responsável (anti-sybil)");

    fail = false;
    try {
      await api.registerStudent("0x8888888888888888888888888888888888888888", ADDRS.school);
    } catch (e) {
      fail = /já registrado/.test(e.message);
    }
    assert(fail, "aluno duplicado é rejeitado");

    // ---- fluxo aluno: matricular, concluir, avaliar (módulo 7 criado em runtime) ----
    const mid = 7;
    setCurrent(ADDRS.studentC);
    await api.enroll(mid);
    const eduBefore = BigInt(H.getState().edu[ADDRS.studentC] || "0");
    const res = await api.completeModule(mid);
    assert(!!res.certId, "conclusão emite certificado");
    assert(
      BigInt(H.getState().edu[ADDRS.studentC]) - eduBefore === 10n * 10n ** 18n,
      "conclusão recompensa 10 EDU"
    );
    await api.assessQuality(mid, 5, "Excelente conteúdo");

    // nota fora de 1-5 rejeitada
    setCurrent(ADDRS.studentB);
    await api.enroll(mid);
    await api.completeModule(mid);
    fail = false;
    try {
      await api.assessQuality(mid, 6, "x");
    } catch (e) {
      fail = /entre 1 e 5/.test(e.message);
    }
    assert(fail, "nota fora de 1-5 é rejeitada");

    fail = false;
    try {
      await api.completeModule(mid);
    } catch (e) {
      fail = /Já concluiu/.test(e.message);
    }
    assert(fail, "conclusão duplicada é rejeitada");

    // avaliação sem conclusão rejeitada (aluno A não concluiu o módulo 7)
    setCurrent(ADDRS.studentA);
    fail = false;
    try {
      await api.assessQuality(mid, 3, "sem concluir");
    } catch (e) {
      fail = /antes de avaliar/.test(e.message);
    }
    assert(fail, "avaliar sem concluir é rejeitado");

    // verificação de certificado
    const v = await api.verify(ADDRS.studentC, mid);
    assert(
      v.valid === true && v.meta.title === "Ciências e Natureza",
      "certificado verificável (status ativo)"
    );
    assert(v.status === 1, "status do certificado é ativo antes da revogação");

    // transferência EDU
    setCurrent(ADDRS.studentC);
    await api.transferEdu(ADDRS.studentB, "2.5");
    assert(BigInt(H.getState().edu[ADDRS.studentB]) > 0n, "transferência de EDU concluída");
    fail = false;
    try {
      await api.transferEdu(ADDRS.studentB, "99999999");
    } catch (e) {
      fail = /Saldo insuficiente/.test(e.message);
    }
    assert(fail, "transferência sem saldo é rejeitada");

    // bônus de qualidade: 2ª avaliação alta no módulo 7 -> conclusão seguinte paga bônus
    setCurrent(ADDRS.studentB);
    await api.assessQuality(mid, 5, "material excelente"); // studentB avalia (2ª avaliação, média 5)
    setCurrent(ADDRS.studentA);
    await api.enroll(mid);
    const bonusRes = await api.completeModule(mid);
    assert(
      BigInt(bonusRes.bonus) === 2000000000000000000n,
      "conclusão em módulo bem avaliado paga bônus de 2 EDU"
    );
    assert(BigInt(bonusRes.reward) === 10000000000000000000n, "recompensa base mantida em 10 EDU");

    // ---- due process de revogação ----
    fail = false;
    try {
      await api.requestRevocation(ADDRS.studentC, mid);
    } catch (e) {
      fail = /escolas/.test(e.message);
    }
    assert(fail, "aluno não pode solicitar revogação (permissão)");

    setCurrent(ADDRS.school);
    await api.requestRevocation(ADDRS.studentC, mid);
    assert(
      (await api.getCertificateStatus(ADDRS.studentC, mid)) === 3,
      "revogação solicitada coloca certificado em APELO (3)"
    );
    const v3 = await api.verify(ADDRS.studentC, mid);
    assert(v3.valid === false && v3.status === 3, "verificação reporta EM APELO");

    fail = false;
    try {
      await api.requestRevocation(ADDRS.studentC, mid);
    } catch (e) {
      fail = /já solicitada/.test(e.message);
    }
    assert(fail, "revogação duplicada é rejeitada");

    setCurrent(ADDRS.studentC);
    await api.appealRevocation(ADDRS.studentC, mid);
    assert(
      (await api.getCertificateStatus(ADDRS.studentC, mid)) === 1,
      "apelo dentro da janela reativa o certificado"
    );

    // finalização após a janela: simulamos o avanço do tempo no estado demo
    setCurrent(ADDRS.school);
    await api.requestRevocation(ADDRS.studentC, mid);
    const allCerts = await api.getAllCertificates();
    const certC3 = allCerts.find((c) => c.student === ADDRS.studentC && c.moduleId === mid);
    H.getState().certificateStates[certC3.certId].revokeRequestedAt =
      Math.floor(Date.now() / 1000) - 8 * 24 * 60 * 60;

    fail = false;
    try {
      setCurrent(ADDRS.studentC);
      await api.appealRevocation(ADDRS.studentC, mid);
    } catch (e) {
      fail = /apelo encerrada/.test(e.message);
    }
    assert(fail, "apelo após a janela é rejeitado");

    setCurrent(ADDRS.school);
    await api.finalizeRevocation(ADDRS.studentC, mid);
    assert(
      (await api.getCertificateStatus(ADDRS.studentC, mid)) === 2,
      "após a janela a revogação se torna definitiva (2)"
    );
    const v4 = await api.verify(ADDRS.studentC, mid);
    assert(
      v4.valid === false && v4.status === 2,
      "certificado revogado deixa de ser verificável (NFT permanece)"
    );

    // auditoria registra todo o ciclo
    const audit = await api.getAudit();
    assert(
      audit.some((a) => a.action === "CERTIFICADO_EM_APELO"),
      "auditoria registra revogação solicitada"
    );
    assert(
      audit.some((a) => a.action === "APELO_REGISTRADO"),
      "auditoria registra apelo"
    );
    assert(
      audit.some((a) => a.action === "CERTIFICADO_REVOGADO"),
      "auditoria registra revogação finalizada"
    );
    assert(
      audit.some((a) => a.action === "ALUNO_CADASTRADO"),
      "auditoria registra aluno"
    );
    assert(
      audit.some((a) => a.action === "MODULO_CRIADO"),
      "auditoria registra módulo"
    );
    assert(
      audit.some((a) => a.action === "PROFESSOR_CADASTRADO"),
      "auditoria registra professor"
    );

    // média de qualidade do professor atualizada
    const dash = await api.dashboard();
    const tq = dash.teacherQuality.find(
      (t) => t.teacher === "0x7777777777777777777777777777777777777777"
    );
    assert(tq && tq.count === 2 && tq.average === 5, "qualidade do professor atualizada (2 × 5)");

    console.log("\nFluxo de ações (identidade, anti-sybil, janelas e due process): OK");
  } catch (e) {
    console.error("ERRO NO FLUXO DE AÇÕES:", e.message);
    process.exitCode = 1;
  }

  console.log("\nSmoke test concluído. processCode:", process.exitCode || 0);
}, 100);
