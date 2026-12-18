/* EducaChain — frontend demo
 * Simulador em JavaScript que espelha 1:1 o contrato EducaChain.sol (+ EduToken.sol).
 * Funciona 100% offline, apenas abrindo index.html. Sem servidor e sem dependências.
 */
(function () {
  "use strict";
  // Produção é Web2 por padrão. O simulador só é criado pelo pitch/testes.
  const APP_DEMO = window.__APP_DEMO === true;
  if (document.body && document.body.classList)
    document.body.classList.add(APP_DEMO ? "demo" : "real");

  // ---------------------------------------------------------------- ADDRESSES
  const ADDRS = {
    owner: "0x1111111111111111111111111111111111111111",
    school: "0x2222222222222222222222222222222222222222",
    teacher: "0x3333333333333333333333333333333333333333",
    teacher2: "0x7777777777777777777777777777777777777702",
    studentA: "0x4444444444444444444444444444444444444444",
    studentB: "0x5555555555555555555555555555555555555555",
    studentC: "0x6666666666666666666666666666666666666666",
    studentD: "0x8888888888888888888888888888888888888802",
    studentE: "0x9999999999999999999999999999999999999902",
  };

  const ROLE_OF = {
    [ADDRS.owner]: "owner",
    [ADDRS.school]: "school",
    [ADDRS.teacher]: "teacher",
    [ADDRS.teacher2]: "teacher",
    [ADDRS.studentA]: "student",
    [ADDRS.studentB]: "student",
    [ADDRS.studentC]: "student",
    [ADDRS.studentD]: "student",
    [ADDRS.studentE]: "student",
  };

  const LABELS = {
    [ADDRS.owner]: "Plataforma (dono)",
    [ADDRS.school]: "Escola",
    [ADDRS.teacher]: "Professor(a) 1",
    [ADDRS.teacher2]: "Professor(a) 2",
    [ADDRS.studentA]: "Aluno(a) A",
    [ADDRS.studentB]: "Aluno(a) B",
    [ADDRS.studentC]: "Aluno(a) C",
    [ADDRS.studentD]: "Aluno(a) D",
    [ADDRS.studentE]: "Aluno(a) E",
  };

  const ROLE_LABELS = {
    owner: "dono",
    school: "escola",
    teacher: "professor",
    student: "aluno",
    none: "visitante",
  };

  const EDU_DECIMALS = 18;
  const REWARD_PER_COMPLETION = (10n * 10n ** 18n).toString();
  const BONUS_PER_COMPLETION = (2n * 10n ** 18n).toString();

  // Regras espelhadas do contrato
  const QUALITY_BONUS_THRESHOLD = 4;
  const QUALITY_BONUS_MIN_ASSESSMENTS = 2;
  const QUALITY_BONUS_WINDOW = 30 * 24 * 60 * 60; // segundos
  const ASSESSMENT_WINDOW = 30 * 24 * 60 * 60;
  const REVOCATION_APPEAL_WINDOW = 7 * 24 * 60 * 60;
  const CERTIFICATE_VALIDITY = 365 * 24 * 60 * 60;
  const MAX_TITLE_LENGTH = 100;
  const MAX_COMMENT_LENGTH = 280;
  const MAX_STUDENTS_PER_GUARDIAN = 3;

  // Status de certificado (enum do contrato)
  const CERT_STATUS = {
    INEXISTENTE: 0,
    ATIVO: 1,
    REVOGADO: 2,
    EM_APELO: 3,
    EXPIRADO: 4,
  };

  // ------------------------------------------------------------- UTILITIES
  const $ = (id) => document.getElementById(id);
  const shortAddr = (a) => (a ? a.slice(0, 6) + "\u2026" + a.slice(-4) : "");
  const now = () => Math.floor(Date.now() / 1000);
  const fmtDate = (ts) =>
    new Date(ts * 1000).toLocaleString("pt-BR", { dateStyle: "short", timeStyle: "short" });

  function cyrb53(str, seed) {
    let h1 = 0xdeadbeef ^ seed,
      h2 = 0x41c6ce57 ^ seed;
    for (let i = 0, ch; i < str.length; i++) {
      ch = str.charCodeAt(i);
      h1 = Math.imul(h1 ^ ch, 2654435761);
      h2 = Math.imul(h2 ^ ch, 1597334677);
    }
    h1 = Math.imul(h1 ^ (h1 >>> 16), 2246822507) ^ Math.imul(h2 ^ (h2 >>> 13), 3266489909);
    h2 = Math.imul(h2 ^ (h2 >>> 16), 2246822507) ^ Math.imul(h1 ^ (h1 >>> 13), 3266489909);
    return 4294967296 * (2097151 & h2) + (h1 >>> 0);
  }
  const certId = (moduleId, addr) =>
    "0x" +
    cyrb53(moduleId + ":" + String(addr).toLowerCase(), 0)
      .toString(16)
      .padStart(64, "0");

  const formatEdu = (bigStr) => Number(bigStr) / 10 ** EDU_DECIMALS;
  const parseEdu = (amountStr) => {
    const n = parseFloat(String(amountStr).replace(",", "."));
    if (isNaN(n) || n < 0) throw new Error("Valor de EDU inválido");
    return BigInt(Math.round(n * 10 ** EDU_DECIMALS)).toString();
  };

  let toastTimer;
  function toast(msg, type) {
    const t = $("toast");
    t.textContent = msg;
    t.className = "toast " + (type || "ok");
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => t.classList.add("hidden"), 4200);
  }

  // ---------------------------------------------------------------- CHAIN (demo)
  const LS_KEY = "educachain_demo_v1";
  const DATA_VERSION = 4;

  class Chain {
    constructor() {
      this.data = null;
      this.load();
    }
    load() {
      const raw = localStorage.getItem(LS_KEY);
      if (raw) {
        try {
          const parsed = JSON.parse(raw);
          if (parsed.version === DATA_VERSION) {
            this.data = parsed;
            return;
          }
        } catch (e) {
          /* reseta */
        }
      }
      this.data = this.seed();
      this.save();
    }
    save() {
      localStorage.setItem(LS_KEY, JSON.stringify(this.data));
    }
    reset() {
      this.data = this.seed();
      this.save();
    }

    seed() {
      const d = {
        version: DATA_VERSION,
        owner: ADDRS.owner,
        schools: {},
        teachers: {},
        students: {},
        guardianStudentCount: {},
        modules: [],
        moduleCounter: 0,
        enrollments: {},
        completed: {},
        assessed: {},
        edu: {},
        rewardPerCompletion: REWARD_PER_COMPLETION,
        bonusPerCompletion: BONUS_PER_COMPLETION,
        assessments: [],
        assessmentCounter: 0,
        certificateMeta: {},
        certificateStates: {},
        audit: [],
        ledger: [],
      };
      // cena inicial completa: 1 escola, 2 professores, 5 alunos e 6 módulos
      this._addSchool(d, ADDRS.school, "Escola cadastrada (seed)", ADDRS.owner);
      this._registerTeacher(d, ADDRS.teacher, "Professor cadastrado (seed)", ADDRS.school);
      this._registerTeacher(d, ADDRS.teacher2, "Professor cadastrado (seed)", ADDRS.school);
      // identidade: alunos sob o professor (3 = teto anti-sybil) e sob a escola
      this._registerStudent(d, ADDRS.studentA, ADDRS.teacher, "Aluno registrado (seed)");
      this._registerStudent(d, ADDRS.studentB, ADDRS.teacher, "Aluno registrado (seed)");
      this._registerStudent(d, ADDRS.studentC, ADDRS.teacher, "Aluno registrado (seed)");
      this._registerStudent(d, ADDRS.studentD, ADDRS.school, "Aluno registrado (seed)");
      this._registerStudent(d, ADDRS.studentE, ADDRS.school, "Aluno registrado (seed)");
      // módulos criados pela escola (creator = ADDRS.school)
      this._createModule(d, "Matemática Básica", ADDRS.teacher, "Módulo criado (seed)");
      this._createModule(d, "Leitura e Alfabetização", ADDRS.teacher, "Módulo criado (seed)");
      this._createModule(d, "Ciências e Natureza", ADDRS.teacher2, "Módulo criado (seed)");
      this._createModule(d, "História do Brasil", ADDRS.teacher, "Módulo criado (seed)");
      this._createModule(d, "Lógica de Programação", ADDRS.teacher2, "Módulo criado (seed)");
      this._createModule(d, "Inglês Iniciante", ADDRS.teacher, "Módulo criado (seed)");
      // módulo 1: bônus de qualidade elegível (2 avaliações altas) — C conclui após e ganha bônus
      this._enroll(d, ADDRS.studentA, 1);
      this._complete(d, ADDRS.studentA, 1);
      this._assess(d, ADDRS.studentA, 1, 5, "Aula dinâmica e clara!", "Avaliação (seed)");
      this._enroll(d, ADDRS.studentB, 1);
      this._complete(d, ADDRS.studentB, 1);
      this._assess(d, ADDRS.studentB, 1, 4, "Ótimos exemplos do dia a dia", "Avaliação (seed)");
      this._enroll(d, ADDRS.studentC, 1);
      this._complete(d, ADDRS.studentC, 1);
      // módulo 2: um certificado ativo + uma conclusão sem avaliação ainda
      this._enroll(d, ADDRS.studentB, 2);
      this._complete(d, ADDRS.studentB, 2);
      this._assess(d, ADDRS.studentB, 2, 5, "Material acessível, recomendo!", "Avaliação (seed)");
      this._enroll(d, ADDRS.studentC, 2);
      this._complete(d, ADDRS.studentC, 2);
      // módulo 3: também elegível para bônus de qualidade
      this._enroll(d, ADDRS.studentC, 3);
      this._complete(d, ADDRS.studentC, 3);
      this._assess(d, ADDRS.studentC, 3, 5, "Experimentos incríveis!", "Avaliação (seed)");
      this._enroll(d, ADDRS.studentD, 3);
      this._complete(d, ADDRS.studentD, 3);
      this._assess(d, ADDRS.studentD, 3, 4, "Aulas práticas e objetivas", "Avaliação (seed)");
      // módulo 4: ativo e sem atividade (para testar matrícula/conclusão)
      // módulo 5: certificado D em apelo e certificado E revogado
      this._enroll(d, ADDRS.studentD, 5);
      this._complete(d, ADDRS.studentD, 5);
      d.certificateStates[certId(5, ADDRS.studentD)] = { revokeRequestedAt: now() };
      this._audit(d, "CERTIFICADO_EM_APELO", ADDRS.studentD + ":5", ADDRS.school);
      this._enroll(d, ADDRS.studentE, 5);
      this._complete(d, ADDRS.studentE, 5);
      d.certificateStates[certId(5, ADDRS.studentE)] = { revoked: true };
      this._audit(d, "CERTIFICADO_REVOGADO", ADDRS.studentE + ":5", ADDRS.school);
      // módulo 6: certificado expirado (conclusão há mais de 365 dias)
      this._enroll(d, ADDRS.studentE, 6);
      this._complete(d, ADDRS.studentE, 6);
      const expiredTs = now() - (CERTIFICATE_VALIDITY + 86400);
      d.completed[ADDRS.studentE][6] = expiredTs;
      d.certificateMeta[certId(6, ADDRS.studentE)].date = expiredTs;
      // exemplo de transferência de EDU (D -> plataforma)
      const transferAmt = BigInt(d.bonusPerCompletion);
      d.edu[ADDRS.studentD] = (BigInt(d.edu[ADDRS.studentD]) - transferAmt).toString();
      d.edu[ADDRS.owner] = (BigInt(d.edu[ADDRS.owner] || "0") + transferAmt).toString();
      this._log(d, "EDU transferido", {
        from: ADDRS.studentD,
        to: ADDRS.owner,
        amount: transferAmt.toString(),
      });
      return d;
    }

    // ---- helpers internos (para seed e reuso) ----
    _addSchool(d, a, why, actor) {
      d.schools[a] = true;
      this._log(d, why, { school: a });
      this._audit(d, "ESCOLA_CADASTRADA", a, actor);
    }
    _registerTeacher(d, a, why, actor) {
      if (d.teachers[a]) throw new Error("Professor já cadastrado");
      d.teachers[a] = {
        active: true,
        moduleCount: 0,
        studentCompletions: 0,
        assessmentCount: 0,
        assessmentSum: 0,
      };
      this._log(d, why, { teacher: a });
      this._audit(d, "PROFESSOR_CADASTRADO", a, actor);
    }
    _registerStudent(d, student, guardian, why) {
      if (d.students[student] && d.students[student].registeredAt)
        throw new Error("Aluno já registrado");
      if (student === guardian) throw new Error("Responsável deve ser outro endereço");
      if (!knownActor(d, guardian))
        throw new Error("Responsável deve ser um ator conhecido (escola, professor ou aluno)");
      if ((d.guardianStudentCount[guardian] || 0) >= MAX_STUDENTS_PER_GUARDIAN)
        throw new Error("Limite de alunos por responsável");
      d.students[student] = {
        active: true,
        guardian,
        registeredAt: now(),
        completionCount: 0,
      };
      d.guardianStudentCount[guardian] = (d.guardianStudentCount[guardian] || 0) + 1;
      this._log(d, why, { student, guardian });
      this._audit(d, "ALUNO_CADASTRADO", student + ":" + guardian, guardian);
    }
    _createModule(d, title, teacher, why) {
      if (!d.teachers[teacher]) throw new Error("Professor não cadastrado");
      if (!title.trim()) throw new Error("Título obrigatório");
      if (title.trim().length > MAX_TITLE_LENGTH) throw new Error("Título muito longo");
      d.moduleCounter++;
      d.modules.push({
        id: d.moduleCounter,
        title: title.trim(),
        teacher,
        creator: ADDRS.school,
        createdAt: now(),
        active: true,
        completions: 0,
        assessmentCount: 0,
        assessmentSum: 0,
        assessmentTimestamps: [],
        assessmentRatings: [],
      });
      d.teachers[teacher].moduleCount++;
      this._log(d, why, { moduleId: d.moduleCounter, title: title.trim(), teacher });
      this._audit(d, "MODULO_CRIADO", "#" + d.moduleCounter + " " + title.trim(), ADDRS.school);
    }
    _enroll(d, student, moduleId) {
      const m = d.modules.find((x) => x.id === moduleId);
      if (!m) throw new Error("Módulo não existe");
      if (!m.active) throw new Error("Módulo inativo");
      const list = (d.enrollments[student] = d.enrollments[student] || []);
      if (list.includes(moduleId)) throw new Error("Já matriculado");
      list.push(moduleId);
      this._log(d, "Aluno matriculado", { student, moduleId });
    }
    _complete(d, student, moduleId) {
      const m = d.modules.find((x) => x.id === moduleId);
      if (!m) throw new Error("Módulo não existe");
      if (!m.active) throw new Error("Módulo inativo");
      const list = d.enrollments[student] || [];
      if (!list.includes(moduleId)) throw new Error("Não matriculado");
      if (d.completed[student] && d.completed[student][moduleId]) throw new Error("Já concluiu");
      d.completed[student] = d.completed[student] || {};
      d.completed[student][moduleId] = now();
      m.completions++;
      d.teachers[m.teacher].studentCompletions++;
      if (d.students[student]) d.students[student].completionCount++;

      let bonus = 0n;
      if (moduleBonusEligible(d, m)) bonus = BigInt(d.bonusPerCompletion);
      const reward = BigInt(d.rewardPerCompletion);

      const cid = certId(moduleId, student);
      d.certificateMeta[cid] = {
        moduleId,
        title: m.title,
        teacher: m.teacher,
        student,
        date: now(),
      };
      d.edu[student] = (BigInt(d.edu[student] || "0") + reward + bonus).toString();
      this._log(d, "Módulo concluído + certificado + EDU", {
        student,
        moduleId,
        certId: cid,
        reward: reward.toString(),
        bonus: bonus.toString(),
      });
      return { certId: cid, reward: reward.toString(), bonus: bonus.toString() };
    }
    _assess(d, student, moduleId, rating, comment, why) {
      const m = d.modules.find((x) => x.id === moduleId);
      if (!m) throw new Error("Módulo não existe");
      if (!d.completed[student] || !d.completed[student][moduleId])
        throw new Error("Conclua o módulo antes de avaliar");
      if (d.assessed[student] && d.assessed[student][moduleId])
        throw new Error("Avaliação já enviada");
      if (rating < 1 || rating > 5) throw new Error("Nota deve estar entre 1 e 5");
      if (comment.length > MAX_COMMENT_LENGTH) throw new Error("Comentário muito longo");
      if (now() > d.completed[student][moduleId] + ASSESSMENT_WINDOW)
        throw new Error("Janela de avaliação encerrada");
      d.assessed[student] = d.assessed[student] || {};
      d.assessed[student][moduleId] = true;
      d.assessmentCounter++;
      d.assessments.push({
        id: d.assessmentCounter,
        student,
        moduleId,
        rating,
        comment: comment || "",
        timestamp: now(),
      });
      m.assessmentCount++;
      m.assessmentSum += rating;
      m.assessmentTimestamps.push(now());
      m.assessmentRatings.push(rating);
      const t = d.teachers[m.teacher];
      t.assessmentCount++;
      t.assessmentSum += rating;
      this._log(d, why || "Qualidade avaliada", { moduleId, student, rating });
    }
    _audit(d, action, detail, actor) {
      d.audit.push({ action, actor: actor || current || ADDRS.owner, detail, ts: now() });
    }
    _log(d, type, detail) {
      d.ledger.push({ ts: now(), type, detail });
    }
  }

  function knownActor(d, a) {
    if (a === d.owner) return true;
    if (d.schools[a]) return true;
    if (d.teachers[a]) return true;
    return !!(d.students[a] && d.students[a].active);
  }

  function moduleBonusEligible(d, m) {
    const windowStart = now() - QUALITY_BONUS_WINDOW;
    let count = 0;
    let sum = 0;
    const ts = m.assessmentTimestamps || [];
    const rt = m.assessmentRatings || [];
    for (let i = 0; i < ts.length; i++) {
      if (ts[i] >= windowStart) {
        count++;
        sum += rt[i];
      }
    }
    return count >= QUALITY_BONUS_MIN_ASSESSMENTS && sum >= count * QUALITY_BONUS_THRESHOLD;
  }

  function statusOf(d, student, moduleId) {
    if (!d.completed[student] || !d.completed[student][moduleId]) return CERT_STATUS.INEXISTENTE;
    const cid = certId(moduleId, student);
    const cs = d.certificateStates[cid];
    if (cs && cs.revoked) return CERT_STATUS.REVOGADO;
    if (cs && cs.revokeRequestedAt) return CERT_STATUS.EM_APELO;
    if (now() > d.completed[student][moduleId] + CERTIFICATE_VALIDITY) return CERT_STATUS.EXPIRADO;
    return CERT_STATUS.ATIVO;
  }

  // ===================================================== API (demo)
  // estado de contexto
  let current = ADDRS.studentA;

  const demo = APP_DEMO ? new Chain() : null;

  function roleOf(addr) {
    return ROLE_OF[addr] || "none";
  }
  function labelOf(addr) {
    return LABELS[addr] || "Carteira " + shortAddr(addr);
  }

  function currentRole() {
    return roleOf(current);
  }

  const api = {
    current: () => current,
    currentRole: currentRole,
    roleOf: roleOf,
    labelOf: labelOf,

    async dashboard() {
      const d = demo.data;
      const certs = Object.keys(d.certificateMeta).length;
      const eduCirculation = Object.values(d.edu).reduce((s, b) => s + BigInt(b || "0"), 0n);
      return {
        modules: d.modules.length,
        schools: Object.keys(d.schools).length,
        teachers: Object.keys(d.teachers).length,
        students: Object.keys(d.students).length,
        completions: d.modules.reduce((s, m) => s + m.completions, 0),
        assessments: d.assessments.length,
        certs,
        eduCirculation,
        teacherQuality: Object.keys(d.teachers).map((t) => {
          const x = d.teachers[t];
          return {
            teacher: t,
            count: x.assessmentCount,
            average: x.assessmentCount ? x.assessmentSum / x.assessmentCount : 0,
            modules: x.moduleCount,
          };
        }),
        moduleStats: d.modules.map((m) => ({
          id: m.id,
          title: m.title,
          teacher: m.teacher,
          completions: m.completions,
          avg: m.assessmentCount ? m.assessmentSum / m.assessmentCount : 0,
          assessments: m.assessmentCount,
          active: m.active,
        })),
      };
    },

    async getIncentives() {
      const d = demo.data;
      return {
        reward: d.rewardPerCompletion,
        bonus: d.bonusPerCompletion,
        threshold: QUALITY_BONUS_THRESHOLD,
        minAssessments: QUALITY_BONUS_MIN_ASSESSMENTS,
        bonusWindowDays: QUALITY_BONUS_WINDOW / 86400,
        assessmentWindowDays: ASSESSMENT_WINDOW / 86400,
        appealWindowDays: REVOCATION_APPEAL_WINDOW / 86400,
        validityDays: CERTIFICATE_VALIDITY / 86400,
        maxStudentsPerGuardian: MAX_STUDENTS_PER_GUARDIAN,
      };
    },

    async registerStudent(student, guardian) {
      const d = demo.data;
      if (!/^0x[0-9a-fA-F]{40}$/.test(student)) throw new Error("Endereço do aluno inválido");
      if (!/^0x[0-9a-fA-F]{40}$/.test(guardian))
        throw new Error("Endereço do responsável inválido");
      if (student.toLowerCase() === guardian.toLowerCase())
        throw new Error("Responsável deve ser outro endereço");
      if (d.students[student] && d.students[student].registeredAt)
        throw new Error("Aluno já registrado");
      if (!knownActor(d, guardian))
        throw new Error("Responsável deve ser um ator conhecido (escola, professor ou aluno)");
      if ((d.guardianStudentCount[guardian] || 0) >= MAX_STUDENTS_PER_GUARDIAN)
        throw new Error("Limite de alunos por responsável (anti-sybil)");
      d.students[student] = {
        active: true,
        guardian,
        registeredAt: now(),
        completionCount: 0,
      };
      d.guardianStudentCount[guardian] = (d.guardianStudentCount[guardian] || 0) + 1;
      demo._log(d, "Aluno registrado", { student, guardian });
      demo._audit(d, "ALUNO_CADASTRADO", student + ":" + guardian, current);
      demo.save();
    },

    async addSchool(a) {
      const d = demo.data;
      if (currentRole() !== "owner") throw new Error("Somente a plataforma pode cadastrar escolas");
      if (!/^0x[0-9a-fA-F]{40}$/.test(a)) throw new Error("Endereço inválido");
      d.schools[a] = true;
      demo._log(d, "Escola cadastrada", { school: a });
      demo._audit(d, "ESCOLA_CADASTRADA", a, current);
      demo.save();
    },

    async registerTeacher(a) {
      const d = demo.data;
      if (currentRole() !== "school")
        throw new Error("Somente escolas podem cadastrar professores");
      if (!/^0x[0-9a-fA-F]{40}$/.test(a)) throw new Error("Endereço inválido");
      if (d.teachers[a]) throw new Error("Professor já cadastrado");
      d.teachers[a] = {
        active: true,
        moduleCount: 0,
        studentCompletions: 0,
        assessmentCount: 0,
        assessmentSum: 0,
      };
      demo._log(d, "Professor cadastrado", { teacher: a });
      demo._audit(d, "PROFESSOR_CADASTRADO", a, current);
      demo.save();
    },

    async createModule(title, teacher) {
      const d = demo.data;
      if (currentRole() !== "school") throw new Error("Somente escolas podem criar módulos");
      if (!d.teachers[teacher]) throw new Error("Professor não cadastrado");
      if (!title.trim()) throw new Error("Título obrigatório");
      if (title.trim().length > MAX_TITLE_LENGTH) throw new Error("Título muito longo");
      d.moduleCounter++;
      d.modules.push({
        id: d.moduleCounter,
        title: title.trim(),
        teacher,
        creator: current,
        createdAt: now(),
        active: true,
        completions: 0,
        assessmentCount: 0,
        assessmentSum: 0,
        assessmentTimestamps: [],
        assessmentRatings: [],
      });
      d.teachers[teacher].moduleCount++;
      demo._log(d, "Módulo criado", { moduleId: d.moduleCounter, title: title.trim(), teacher });
      demo._audit(d, "MODULO_CRIADO", "#" + d.moduleCounter + " " + title.trim(), current);
      demo.save();
    },

    async setModuleActive(id, active) {
      const d = demo.data;
      const m = d.modules.find((x) => x.id === id);
      if (!m) throw new Error("Módulo não existe");
      if (currentRole() !== "school") throw new Error("Somente escolas podem alterar módulos");
      if (m.creator !== current) throw new Error("Somente a escola do módulo pode alterá-lo");
      m.active = active;
      demo._log(d, active ? "Módulo ativado" : "Módulo desativado", { moduleId: id });
      demo._audit(d, active ? "MODULO_ATIVADO" : "MODULO_DESATIVADO", "#" + id, current);
      demo.save();
    },

    async enroll(id) {
      const d = demo.data;
      if (!d.students[current] || !d.students[current].active)
        throw new Error("Aluno não registrado — cadastre-se como aluno primeiro");
      const m = d.modules.find((x) => x.id === id);
      if (!m) throw new Error("Módulo não existe");
      if (!m.active) throw new Error("Módulo inativo");
      const list = (d.enrollments[current] = d.enrollments[current] || []);
      if (list.includes(id)) throw new Error("Já matriculado");
      list.push(id);
      demo._log(d, "Aluno matriculado", { student: current, moduleId: id });
      demo.save();
    },

    async completeModule(id) {
      const d = demo.data;
      if (!d.students[current] || !d.students[current].active)
        throw new Error("Aluno não registrado — cadastre-se como aluno primeiro");
      const m = d.modules.find((x) => x.id === id);
      if (!m) throw new Error("Módulo não existe");
      if (!m.active) throw new Error("Módulo inativo");
      const list = d.enrollments[current] || [];
      if (!list.includes(id)) throw new Error("Não matriculado — matricule-se primeiro");
      if (d.completed[current] && d.completed[current][id])
        throw new Error("Já concluiu este módulo");
      d.completed[current] = d.completed[current] || {};
      d.completed[current][id] = now();
      m.completions++;
      d.teachers[m.teacher].studentCompletions++;
      d.students[current].completionCount++;

      let bonus = 0n;
      if (moduleBonusEligible(d, m)) bonus = BigInt(d.bonusPerCompletion);
      const reward = BigInt(d.rewardPerCompletion);

      const cid = certId(id, current);
      d.certificateMeta[cid] = {
        moduleId: id,
        title: m.title,
        teacher: m.teacher,
        student: current,
        date: now(),
      };
      d.edu[current] = (BigInt(d.edu[current] || "0") + reward + bonus).toString();
      demo._log(d, "Módulo concluído + certificado + EDU", {
        student: current,
        moduleId: id,
        certId: cid,
        reward: reward.toString(),
        bonus: bonus.toString(),
      });
      demo.save();
      return { certId: cid, reward: reward.toString(), bonus: bonus.toString() };
    },

    async assessQuality(id, rating, comment) {
      const d = demo.data;
      if (!d.students[current] || !d.students[current].active)
        throw new Error("Aluno não registrado — cadastre-se como aluno primeiro");
      if (!d.completed[current] || !d.completed[current][id])
        throw new Error("Conclua o módulo antes de avaliar");
      if (d.assessed[current] && d.assessed[current][id]) throw new Error("Avaliação já enviada");
      if (rating < 1 || rating > 5) throw new Error("Nota deve estar entre 1 e 5");
      if (comment.length > MAX_COMMENT_LENGTH) throw new Error("Comentário muito longo");
      if (now() > d.completed[current][id] + ASSESSMENT_WINDOW)
        throw new Error("Janela de avaliação encerrada");
      d.assessed[current] = d.assessed[current] || {};
      d.assessed[current][id] = true;
      d.assessmentCounter++;
      d.assessments.push({
        id: d.assessmentCounter,
        student: current,
        moduleId: id,
        rating,
        comment: comment || "",
        timestamp: now(),
      });
      const m = d.modules.find((x) => x.id === id);
      m.assessmentCount++;
      m.assessmentSum += rating;
      m.assessmentTimestamps.push(now());
      m.assessmentRatings.push(rating);
      const t = d.teachers[m.teacher];
      t.assessmentCount++;
      t.assessmentSum += rating;
      demo._log(d, "Qualidade avaliada", { moduleId: id, student: current, rating });
      demo.save();
    },

    async verify(student, moduleId) {
      const d = demo.data;
      const status = statusOf(d, student, moduleId);
      if (status === CERT_STATUS.INEXISTENTE) return { valid: false, status: 0, meta: null };
      const cid = certId(moduleId, student);
      return {
        valid: status === CERT_STATUS.ATIVO,
        status,
        meta: d.certificateMeta[cid],
      };
    },

    async requestRevocation(student, moduleId) {
      const d = demo.data;
      const m = d.modules.find((x) => x.id === moduleId);
      if (!m) throw new Error("Módulo não existe");
      if (currentRole() !== "school") throw new Error("Somente escolas podem solicitar revogação");
      if (m.creator !== current) throw new Error("Somente a escola do módulo pode revogar");
      if (!d.completed[student] || !d.completed[student][moduleId])
        throw new Error("Certificado não existe");
      const cid = certId(moduleId, student);
      const cs = (d.certificateStates[cid] = d.certificateStates[cid] || {});
      if (cs.revoked) throw new Error("Certificado já revogado");
      if (cs.revokeRequestedAt) throw new Error("Revogação já solicitada");
      cs.revokeRequestedAt = now();
      demo._log(d, "Revogação solicitada (em apelo)", { student, moduleId, certId: cid });
      demo._audit(d, "CERTIFICADO_EM_APELO", student + ":#" + moduleId, current);
      demo.save();
      return { certId: cid, status: CERT_STATUS.EM_APELO };
    },

    async appealRevocation(student, moduleId) {
      const d = demo.data;
      if (!d.completed[student] || !d.completed[student][moduleId])
        throw new Error("Certificado não existe");
      if (current !== student && !(d.students[student] && d.students[student].guardian === current))
        throw new Error("Somente o aluno ou responsável pode apelar");
      const cid = certId(moduleId, student);
      const cs = d.certificateStates[cid];
      if (!cs || !cs.revokeRequestedAt) throw new Error("Certificado não está em apelo");
      if (cs.revoked) throw new Error("Certificado já revogado");
      if (now() > cs.revokeRequestedAt + REVOCATION_APPEAL_WINDOW)
        throw new Error("Janela de apelo encerrada");
      cs.revokeRequestedAt = 0;
      demo._log(d, "Apelo registrado (certificado reativado)", { student, moduleId, certId: cid });
      demo._audit(d, "APELO_REGISTRADO", student + ":#" + moduleId, current);
      demo.save();
      return { certId: cid, status: CERT_STATUS.ATIVO };
    },

    async finalizeRevocation(student, moduleId) {
      const d = demo.data;
      const m = d.modules.find((x) => x.id === moduleId);
      if (!m) throw new Error("Módulo não existe");
      if (currentRole() !== "school") throw new Error("Somente escolas podem finalizar revogação");
      if (m.creator !== current) throw new Error("Somente a escola do módulo pode revogar");
      if (!d.completed[student] || !d.completed[student][moduleId])
        throw new Error("Certificado não existe");
      const cid = certId(moduleId, student);
      const cs = d.certificateStates[cid];
      if (!cs || !cs.revokeRequestedAt) throw new Error("Certificado não está em apelo");
      if (now() <= cs.revokeRequestedAt + REVOCATION_APPEAL_WINDOW)
        throw new Error("Janela de apelo ainda aberta");
      cs.revoked = true;
      cs.revokeRequestedAt = 0;
      demo._log(d, "Certificado revogado definitivamente", { student, moduleId, certId: cid });
      demo._audit(d, "CERTIFICADO_REVOGADO", student + ":#" + moduleId, current);
      demo.save();
      return { certId: cid, status: CERT_STATUS.REVOGADO };
    },

    async getCertificateStatus(student, moduleId) {
      return statusOf(demo.data, student, moduleId);
    },

    async getAudit() {
      const d = demo.data;
      return [...d.audit].reverse();
    },

    async getAssessments() {
      const d = demo.data;
      return [...d.assessments].reverse().map((a) => ({ ...a }));
    },

    async getCertificates(student) {
      const d = demo.data;
      const out = [];
      for (const cid in d.certificateMeta) {
        if (d.certificateMeta[cid].student === student)
          out.push({
            certId: cid,
            ...d.certificateMeta[cid],
            status: statusOf(d, student, d.certificateMeta[cid].moduleId),
          });
      }
      return out;
    },

    async getAllCertificates() {
      const d = demo.data;
      return Object.entries(d.certificateMeta).map(([certId, meta]) => ({
        certId,
        ...meta,
        status: statusOf(d, meta.student, meta.moduleId),
      }));
    },

    async getStudents() {
      const d = demo.data;
      return Object.entries(d.students).map(([addr, s]) => ({ address: addr, ...s }));
    },

    async balance(student) {
      const d = demo.data;
      return d.edu[student] || "0";
    },

    async transferEdu(to, amountEdu) {
      const d = demo.data;
      const wei = parseEdu(amountEdu);
      const bal = BigInt(d.edu[current] || "0");
      if (bal < BigInt(wei)) throw new Error("Saldo insuficiente");
      if (!/^0x[0-9a-fA-F]{40}$/.test(to)) throw new Error("Endereço de destino inválido");
      d.edu[current] = (bal - BigInt(wei)).toString();
      d.edu[to] = (BigInt(d.edu[to] || "0") + BigInt(wei)).toString();
      demo._log(d, "EDU transferido", { from: current, to, amount: wei });
      demo.save();
    },

    async getLedger() {
      const d = demo.data;
      return [...d.ledger].reverse();
    },

    async reset() {
      demo.reset();
      current = ADDRS.studentA;
    },
  };

  // ============================================================ RENDERING
  const esc = (s) =>
    String(s).replace(
      /[&<>"']/g,
      (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]
    );

  function renderWalletSelect() {
    const sel = $("wallet");
    sel.innerHTML = "";
    Object.values(ADDRS).forEach((a) => {
      const o = document.createElement("option");
      o.value = a;
      o.textContent = labelOf(a) + " · " + shortAddr(a);
      sel.appendChild(o);
    });
    sel.value = current;
  }

  async function renderAll() {
    renderWalletSelect();
    await Promise.all([
      renderDashboard(),
      renderSchools(),
      renderTeachers(),
      renderStudents(),
      renderModuleAdmin(),
      renderTrilha(),
      renderMyCerts(),
      renderAssessForm(),
      renderAssessList(),
      renderCertList(),
      renderEdu(),
      renderAudit(),
      renderLedger(),
      renderRoleBar(),
    ]);
  }

  function renderRoleBar() {
    const r = currentRole();
    const badge = document.querySelector(".wallet-select label");
    badge.innerHTML = "Atuando como <span class='role-tag " + r + "'>" + ROLE_LABELS[r] + "</span>";
  }

  function starString(n) {
    return "\u2605".repeat(n) + "\u2606".repeat(5 - n);
  }

  const AUDIT_LABELS = {
    ESCOLA_CADASTRADA: "Escola cadastrada",
    ESCOLA_REMOVIDA: "Escola removida",
    PROFESSOR_CADASTRADO: "Professor cadastrado",
    PROFESSOR_DESATIVADO: "Professor desativado",
    ALUNO_CADASTRADO: "Aluno registrado",
    MODULO_CRIADO: "Módulo criado",
    MODULO_ATIVADO: "Módulo ativado",
    MODULO_DESATIVADO: "Módulo desativado",
    CERTIFICADO_EM_APELO: "Revogação solicitada (em apelo)",
    APELO_REGISTRADO: "Apelo registrado",
    CERTIFICADO_REVOGADO: "Certificado revogado",
    RECOMPENSA_ATUALIZADA: "Recompensa atualizada",
    BONUS_ATUALIZADO: "Bônus atualizado",
    EDU_CONCEDIDO: "EDU concedido",
  };

  function certStatusBadge(status) {
    switch (status) {
      case CERT_STATUS.REVOGADO:
        return '<span class="pill amber">REVOGADO</span>';
      case CERT_STATUS.EM_APELO:
        return '<span class="pill violet">EM APELO</span>';
      case CERT_STATUS.EXPIRADO:
        return '<span class="pill amber">EXPIRADO</span>';
      default:
        return '<span class="pill green">ATIVO</span>';
    }
  }

  async function renderDashboard() {
    const data = await api.dashboard();
    const el = $("statsRow");
    el.innerHTML = [
      ["Módulos ativos", data.modules],
      ["Escolas", data.schools],
      ["Professores", data.teachers],
      ["Alunos", data.students],
      ["Conclusões", data.completions],
      ["Avaliações", data.assessments],
      ["Certificados", data.certs],
      [
        "EDU em circulação",
        formatEdu(data.eduCirculation).toLocaleString("pt-BR", { maximumFractionDigits: 0 }),
      ],
    ]
      .map(
        ([l, v]) =>
          '<div class="stat"><div class="num">' + v + '</div><div class="lbl">' + l + "</div></div>"
      )
      .join("");

    $("teacherQuality").innerHTML = data.teacherQuality.length
      ? data.teacherQuality
          .map(
            (t) =>
              '<div class="list-item"><span><span class="mono">' +
              shortAddr(t.teacher) +
              "</span> · " +
              t.modules +
              " módulo(s)</span>" +
              '<span class="pill ' +
              (t.count ? "green" : "amber") +
              '">' +
              t.average.toFixed(1) +
              " / 5 (" +
              t.count +
              " avaliações)</span></div>"
          )
          .join("")
      : '<p class="muted">Nenhum professor cadastrado ainda.</p>';

    $("moduleStats").innerHTML = data.moduleStats.length
      ? data.moduleStats
          .map(
            (m) =>
              '<div class="list-item"><span><b>#' +
              m.id +
              "</b> " +
              esc(m.title) +
              '<br><span class="muted mono">' +
              shortAddr(m.teacher) +
              "</span></span>" +
              '<span class="pill violet">' +
              m.completions +
              " concluídos</span>" +
              '<span class="pill ' +
              (m.avg ? "green" : "amber") +
              '">nota ' +
              m.avg.toFixed(1) +
              "</span></div>"
          )
          .join("")
      : '<p class="muted">Nenhum módulo criado ainda.</p>';
  }

  async function renderSchools() {
    const d = demo.data;
    const list = Object.keys(d.schools);
    $("schoolList").innerHTML = list.length
      ? list
          .map(
            (a) =>
              '<div class="list-item"><span class="mono">' +
              a +
              '</span><span class="pill green">escola ativa</span></div>'
          )
          .join("")
      : '<p class="muted">Nenhuma escola.</p>';
  }

  async function renderTeachers() {
    const d = demo.data;
    const list = Object.keys(d.teachers);
    $("teacherList").innerHTML = list.length
      ? list
          .map(
            (a) =>
              '<div class="list-item"><span class="mono">' +
              a +
              "</span><span class='pill violet'>" +
              d.teachers[a].moduleCount +
              " módulos</span></div>"
          )
          .join("")
      : '<p class="muted">Nenhum professor.</p>';

    // select para criar módulo
    const sel = $("moduleTeacher");
    sel.innerHTML = list.length
      ? list.map((a) => '<option value="' + a + '">' + shortAddr(a) + "</option>").join("")
      : '<option value="">— cadastre um professor —</option>';
  }

  async function renderStudents() {
    const d = demo.data;
    const list = Object.keys(d.students);
    $("studentList").innerHTML = list.length
      ? list
          .map(
            (a) =>
              '<div class="list-item"><span class="mono">' +
              a +
              "</span><span class='pill green'>aluno ativo</span>" +
              '<span class="muted">respon. ' +
              shortAddr(d.students[a].guardian) +
              "</span></div>"
          )
          .join("")
      : '<p class="muted">Nenhum aluno registrado.</p>';
  }

  async function renderModuleAdmin() {
    const d = demo.data;
    $("moduleList").innerHTML = d.modules.length
      ? d.modules
          .map((m) => {
            const canToggle = currentRole() === "school" && m.creator === current;
            const toggle = canToggle
              ? '<button data-action="toggle" data-id="' +
                m.id +
                '" class="btn">' +
                (m.active ? "desativar" : "ativar") +
                "</button>"
              : '<span class="pill ' +
                (m.active ? "green" : "amber") +
                '">' +
                (m.active ? "ativo" : "inativo") +
                "</span>";
            return (
              '<div class="list-item"><span><b>#' +
              m.id +
              "</b> " +
              esc(m.title) +
              "</span>" +
              toggle +
              "</div>"
            );
          })
          .join("")
      : '<p class="muted">Nenhum módulo criado.</p>';
  }

  async function renderTrilha() {
    const d = demo.data;
    const isStudent = !!(d.students[current] && d.students[current].active);
    const completed = d.completed[current] || {};
    const enrolled = d.enrollments[current] || [];
    const boxes = d.modules.map((m) => {
      const isEnrolled = enrolled.includes(m.id);
      const isDone = !!completed[m.id];
      if (!m.active && !isDone) {
        return (
          '<div class="list-item"><span><b>#' +
          m.id +
          "</b> " +
          esc(m.title) +
          "</span><span class='pill amber'>inativo</span></div>"
        );
      }
      let btn;
      if (!isStudent) {
        btn = '<span class="pill amber">registre-se como aluno</span>';
      } else if (isDone) {
        btn = '<span class="pill green">concluído + certificado</span>';
      } else if (isEnrolled) {
        btn =
          '<button data-action="complete" data-id="' +
          m.id +
          '" class="btn primary">Concluir + ganhar EDU</button>';
      } else {
        btn = '<button data-action="enroll" data-id="' + m.id + '" class="btn">Matricular</button>';
      }
      return (
        '<div class="list-item"><span><b>#' +
        m.id +
        "</b> " +
        esc(m.title) +
        "<br><span class='muted mono'>" +
        shortAddr(m.teacher) +
        "</span></span>" +
        btn +
        "</div>"
      );
    });
    $("trilhaList").innerHTML = boxes.length
      ? boxes.join("")
      : '<p class="muted">Nenhum módulo disponível.</p>';
  }

  async function renderMyCerts() {
    const certs = await api.getCertificates(current);
    $("myCerts").innerHTML = certs.length
      ? certs
          .map(
            (c) =>
              '<div class="assess-item"><div>' +
              certStatusBadge(c.status) +
              " · #" +
              c.moduleId +
              " " +
              esc(c.title) +
              "</div>" +
              '<div class="hash">' +
              c.certId +
              "</div>" +
              '<div class="muted">Emitido em ' +
              fmtDate(c.date) +
              " · professor " +
              shortAddr(c.teacher) +
              "</div></div>"
          )
          .join("")
      : '<p class="muted">Você ainda não possui certificados. Conclua um módulo na aba "Minha Trilha".</p>';
  }

  async function renderAssessForm() {
    const d = demo.data;
    const completed = d.completed[current] || {};
    const assessed = d.assessed[current] || {};
    const options = d.modules
      .filter((m) => completed[m.id] && !assessed[m.id])
      .map((m) => '<option value="' + m.id + '">#' + m.id + " " + esc(m.title) + "</option>");
    $("assessModule").innerHTML = options.length
      ? options.join("")
      : '<option value="">— conclua um módulo para avaliar —</option>';
  }

  async function renderAssessList() {
    const list = await api.getAssessments();
    $("assessList").innerHTML = list.length
      ? list
          .map(
            (a) =>
              '<div class="assess-item"><span class="stars-shown">' +
              starString(a.rating) +
              "</span> " +
              a.rating +
              "/5" +
              "<div>" +
              esc(a.comment || "<sem comentário>") +
              "</div>" +
              '<div class="muted">módulo #' +
              a.moduleId +
              " · " +
              shortAddr(a.student) +
              " · " +
              fmtDate(a.timestamp) +
              "</div></div>"
          )
          .join("")
      : '<p class="muted">Nenhuma avaliação registrada ainda.</p>';
  }

  async function renderCertList() {
    const certs = await api.getAllCertificates();
    $("certList").innerHTML = certs.length
      ? certs
          .map(
            (c) =>
              '<div class="list-item"><span>#' +
              c.moduleId +
              " " +
              esc(c.title) +
              " · " +
              shortAddr(c.student) +
              "</span>" +
              '<span class="hash">' +
              c.certId.slice(0, 18) +
              "\u2026</span>" +
              certStatusBadge(c.status) +
              "</div>"
          )
          .join("")
      : '<p class="muted">Nenhum certificado emitido.</p>';
  }

  async function renderEdu() {
    const bal = await api.balance(current);
    $("eduBalance").textContent =
      formatEdu(bal).toLocaleString("pt-BR", { maximumFractionDigits: 2 }) + " EDU";

    const inc = await api.getIncentives();
    $("incentiveInfo").innerHTML =
      '<div class="list-item"><span>Recompensa por conclusão</span><span class="pill green">+' +
      formatEdu(inc.reward).toLocaleString("pt-BR", { maximumFractionDigits: 2 }) +
      " EDU</span></div>" +
      '<div class="list-item"><span>Bônus de qualidade (módulo com nota média >= ' +
      inc.threshold +
      " e >= " +
      inc.minAssessments +
      " avaliações recentes)</span><span class='pill violet'>+" +
      formatEdu(inc.bonus).toLocaleString("pt-BR", { maximumFractionDigits: 2 }) +
      " EDU</span></div>" +
      '<div class="list-item"><span>Janela de avaliações para bônus</span><span class="pill">' +
      inc.bonusWindowDays +
      " dias</span></div>" +
      '<div class="list-item"><span>Janela para avaliar após concluir</span><span class="pill">' +
      inc.assessmentWindowDays +
      " dias</span></div>" +
      '<div class="list-item"><span>Validade do certificado</span><span class="pill">' +
      inc.validityDays +
      " dias</span></div>" +
      '<div class="list-item"><span>Anti-sybil: alunos por responsável</span><span class="pill">máx. ' +
      inc.maxStudentsPerGuardian +
      "</span></div>";

    const d = demo.data;
    const transfers = d.ledger.filter((l) => l.type === "EDU transferido").reverse();
    $("eduLedger").innerHTML = transfers.length
      ? transfers
          .map(
            (t) =>
              '<div class="list-item"><span>' +
              shortAddr(t.detail.from) +
              " \u2192 " +
              shortAddr(t.detail.to) +
              "</span>" +
              '<span class="pill green">' +
              formatEdu(t.detail.amount).toLocaleString("pt-BR", { maximumFractionDigits: 2 }) +
              " EDU</span></div>"
          )
          .join("")
      : '<p class="muted">Nenhuma transferência ainda.</p>';
  }

  async function renderAudit() {
    const list = await api.getAudit();
    $("auditList").innerHTML = list.length
      ? list
          .map(
            (a) =>
              '<div class="ledger-item"><div><b>' +
              esc(AUDIT_LABELS[a.action] || a.action) +
              "</b> · " +
              fmtDate(a.ts) +
              "</div>" +
              '<div class="muted">ator ' +
              shortAddr(a.actor) +
              " · " +
              esc(a.detail) +
              "</div></div>"
          )
          .join("")
      : '<p class="muted">Nenhuma ação sensível registrada ainda.</p>';
  }

  async function renderLedger() {
    const list = await api.getLedger();
    $("ledgerList").innerHTML = list.length
      ? list
          .map(
            (l) =>
              '<div class="ledger-item"><div><b>' +
              esc(l.type) +
              "</b> · " +
              fmtDate(l.ts) +
              "</div>" +
              '<div class="hash">' +
              JSON.stringify(l.detail) +
              "</div></div>"
          )
          .join("")
      : '<p class="muted">Registros aparecerão aqui conforme a rede é utilizada.</p>';
  }

  // ============================================================ ACTIONS
  async function run(fn, successMsg) {
    try {
      await fn();
      if (successMsg) toast(successMsg, "ok");
      await renderAll();
    } catch (e) {
      toast(e.message, "error");
    }
  }

  function wire() {
    // tabs
    document.querySelectorAll(".tab").forEach((btn) => {
      btn.addEventListener("click", () => {
        document.querySelectorAll(".tab").forEach((b) => b.classList.remove("active"));
        document.querySelectorAll(".panel").forEach((p) => p.classList.remove("active"));
        btn.classList.add("active");
        $("tab-" + btn.dataset.tab).classList.add("active");
      });
    });

    // wallet
    $("wallet").addEventListener("change", (e) => {
      current = e.target.value;
      renderAll();
    });

    $("resetBtn").addEventListener("click", () =>
      run(() => api.reset(), "Demo reiniciada com dados iniciais")
    );

    // gestão
    $("addSchoolForm").addEventListener("submit", (e) => {
      e.preventDefault();
      const a = $("schoolAddr").value.trim();
      run(() => api.addSchool(a), "Escola cadastrada");
      e.target.reset();
    });
    $("addTeacherForm").addEventListener("submit", (e) => {
      e.preventDefault();
      const a = $("teacherAddr").value.trim();
      run(() => api.registerTeacher(a), "Professor cadastrado");
      e.target.reset();
    });
    $("studentForm").addEventListener("submit", (e) => {
      e.preventDefault();
      const student = $("studentAddr").value.trim();
      const guardian = $("studentGuardian").value.trim();
      run(
        () => api.registerStudent(student, guardian),
        "Aluno registrado com responsável (anti-sybil)"
      );
      e.target.reset();
    });
    $("moduleForm").addEventListener("submit", (e) => {
      e.preventDefault();
      const title = $("moduleTitle").value.trim();
      const teacher = $("moduleTeacher").value;
      run(() => api.createModule(title, teacher), "Módulo criado");
      e.target.reset();
    });

    // gestão de módulos (delegação de clique)
    $("moduleList").addEventListener("click", (e) => {
      const btn = e.target.closest("[data-action]");
      if (!btn || btn.dataset.action !== "toggle") return;
      const id = Number(btn.dataset.id);
      const active = btn.textContent.trim() === "ativar";
      run(() => api.setModuleActive(id, active), active ? "Módulo ativado" : "Módulo desativado");
    });

    // trilha (delegação de clique)
    $("trilhaList").addEventListener("click", (e) => {
      const btn = e.target.closest("[data-action]");
      if (!btn) return;
      const id = Number(btn.dataset.id);
      if (btn.dataset.action === "enroll") run(() => api.enroll(id), "Matrícula registrada");
      if (btn.dataset.action === "complete")
        run(async () => {
          const r = await api.completeModule(id);
          let msg =
            "Certificado emitido + " +
            formatEdu(r.reward).toLocaleString("pt-BR", { maximumFractionDigits: 2 }) +
            " EDU";
          if (BigInt(r.bonus) > 0n) {
            msg +=
              " + bônus de qualidade " +
              formatEdu(r.bonus).toLocaleString("pt-BR", { maximumFractionDigits: 2 }) +
              " EDU";
          }
          toast(msg, "ok");
        });
    });

    // qualidade
    $("assessForm").addEventListener("submit", (e) => {
      e.preventDefault();
      const id = Number($("assessModule").value || 0);
      const rating = Number(document.querySelector('input[name="rating"]:checked').value);
      const comment = $("assessComment").value.trim();
      run(() => api.assessQuality(id, rating, comment), "Avaliação gravada de forma imutável");
      $("assessComment").value = "";
    });

    // certificados
    $("verifyForm").addEventListener("submit", async (e) => {
      e.preventDefault();
      const student = $("verifyStudent").value.trim();
      const moduleId = Number($("verifyModule").value);
      try {
        const r = await api.verify(student, moduleId);
        if (!r.valid && r.status === 0) {
          $("verifyResult").innerHTML =
            '<div class="verify-box no">Certificado não encontrado. Verifique o endereço e o ID do módulo.</div>';
          return;
        }
        const msg =
          r.status === CERT_STATUS.ATIVO
            ? "Certificado válido e ativo"
            : r.status === CERT_STATUS.EM_APELO
              ? "Certificado em apelo (revogação em análise)"
              : r.status === CERT_STATUS.REVOGADO
                ? "Certificado revogado"
                : "Certificado expirado";
        $("verifyResult").innerHTML =
          '<div class="verify-box ' +
          (r.status === CERT_STATUS.ATIVO ? "ok" : "no") +
          '"><div>' +
          certStatusBadge(r.status) +
          " — " +
          esc(msg) +
          " · em poder de " +
          shortAddr(student) +
          "</div>" +
          "<div class='muted'>Módulo #" +
          r.meta.moduleId +
          " " +
          esc(r.meta.title) +
          " · emitido em " +
          fmtDate(r.meta.date) +
          "</div>" +
          '<div class="hash">' +
          certId(moduleId, student) +
          "</div></div>";
      } catch (err) {
        toast(err.message, "error");
      }
    });

    $("revokeForm").addEventListener("submit", (e) => {
      e.preventDefault();
      const student = $("revokeStudent").value.trim();
      const moduleId = Number($("revokeModule").value);
      run(
        () => api.requestRevocation(student, moduleId),
        "Revogação solicitada — certificado entrou em apelo"
      );
      e.target.reset();
    });

    $("appealForm").addEventListener("submit", (e) => {
      e.preventDefault();
      const student = $("appealStudent").value.trim();
      const moduleId = Number($("appealModule").value);
      run(
        () => api.appealRevocation(student, moduleId),
        "Apelo registrado — certificado reativado"
      );
      e.target.reset();
    });

    $("finalizeForm").addEventListener("submit", (e) => {
      e.preventDefault();
      const student = $("finalizeStudent").value.trim();
      const moduleId = Number($("finalizeModule").value);
      run(
        () => api.finalizeRevocation(student, moduleId),
        "Revogação finalizada — certificado revogado"
      );
      e.target.reset();
    });

    // EDU
    $("eduForm").addEventListener("submit", (e) => {
      e.preventDefault();
      const to = $("eduTo").value.trim();
      const amount = $("eduAmount").value.trim();
      run(() => api.transferEdu(to, amount), "EDU transferido");
      e.target.reset();
    });
  }

  // ============================================================ PLATAFORMA WEB2
  // Módulo da plataforma Web2 (email/senha). Requer backend em /api (localhost:3000).
  // O demo onchain acima continua funcionando 100% offline — esta seção fala com
  // a API REST e só está ativa quando o backend responde.
  const web2 = (function () {
    const API = (window.WEB2_API_BASE || "") + "/api";
    const LS_TOKEN = "educachain_web2_token";
    const LS_USER = "educachain_web2_user";

    function token() {
      return localStorage.getItem(LS_TOKEN);
    }
    function user() {
      try {
        return JSON.parse(localStorage.getItem(LS_USER) || "null");
      } catch (e) {
        return null;
      }
    }

    async function req(path, opts) {
      opts = opts || {};
      const headers = Object.assign({ "Content-Type": "application/json" }, opts.headers || {});
      if (token()) headers.Authorization = "Bearer " + token();
      const res = await fetch(API + path, {
        method: opts.method || "GET",
        headers,
        body: opts.body ? JSON.stringify(opts.body) : undefined,
      });
      let data = null;
      try {
        data = await res.json();
      } catch (e) {
        /* corpo não-JSON */
      }
      if (!res.ok) {
        const msg = (data && data.error) || "HTTP " + res.status;
        if (res.status === 401) {
          setLoggedOut();
        }
        throw new Error(msg);
      }
      return data;
    }

    const api2 = {
      login: (email, password) => req("/auth/login", { method: "POST", body: { email, password } }),
      register: (body) => req("/auth/register", { method: "POST", body }),
      nonce: (address) => req("/auth/nonce", { method: "POST", body: { address } }),
      linkWallet: (body) => req("/auth/link-wallet", { method: "POST", body }),
      courses: () => req("/courses"),
      createCourse: (title, description) =>
        req("/courses", { method: "POST", body: { title, description } }),
      enroll: (courseId, userId, role) =>
        req("/courses/" + courseId + "/enroll", {
          method: "POST",
          body: { user_id: userId, role },
        }),
      students: () => req("/students"),
      createAchievement: (body) => req("/achievements", { method: "POST", body }),
      teacherAchievements: () => req("/achievements"),
      ranking: () => req("/ranking"),
      dashboard: () => req("/me/dashboard"),
      cycleClose: () => req("/cycle/close", { method: "POST" }),
      balance: () => req("/me/balance"),
      withdraw: () => req("/me/withdraw", { method: "POST" }),
      rewards: () => req("/me/rewards"),
      users: () => req("/users"),
      audit: () => req("/audit"),
      onchainBalance: () => req("/me/onchain-balance"),
      identityRegister: (userId) =>
        req("/identity/register", { method: "POST", body: { user_id: userId } }),
      identityRemove: (userId) =>
        req("/identity/remove", { method: "POST", body: { user_id: userId } }),
      tokenPause: () => req("/token/pause", { method: "POST" }),
      tokenUnpause: () => req("/token/unpause", { method: "POST" }),
    };

    const el = (id) => document.getElementById(id);
    const fmtEdu = (s) =>
      Number(s || 0).toLocaleString("pt-BR", { maximumFractionDigits: 8 }) + " EDU";
    const ROLE_TABS = {
      DIRECTOR: ["Visão geral", "Turmas", "Usuários", "Identidade", "Token EDU", "Auditoria"],
      TEACHER: ["Conquistas"],
      STUDENT: ["Meu painel", "Resgatar EDU"],
    };
    let onchainReady = false;
    let activeRoleTab = {};

    function renderRoleNav(role) {
      const bar = el("tabBar");
      if (!bar) return;
      const tabs = ROLE_TABS[role] || [];
      const active =
        activeRoleTab[role] && tabs.includes(activeRoleTab[role]) ? activeRoleTab[role] : tabs[0];
      bar.innerHTML = tabs
        .map(
          (name, i) =>
            `<button data-role-tab="${name}" class="tab ${name === active ? "active" : ""}">${name}</button>`
        )
        .join("");
      bar.querySelectorAll(".tab").forEach((button) =>
        button.addEventListener("click", () => {
          bar.querySelectorAll(".tab").forEach((b) => b.classList.toggle("active", b === button));
          activeRoleTab[role] = button.textContent;
          showRoleView(role, button.textContent);
        })
      );
      showRoleView(role, active);
    }

    function showRoleView(role, tabName) {
      const base = {
        DIRECTOR: "web2ViewDirector",
        TEACHER: "web2ViewTeacher",
        STUDENT: "web2ViewStudent",
      }[role];
      if (!base) return;
      const map = {
        "Visão geral": base + "Overview",
        Turmas: base + "Courses",
        Usuários: base + "Users",
        Identidade: base + "Identity",
        "Token EDU": base + "Token",
        Auditoria: base + "Audit",
        Conquistas: base + "Achievements",
        "Meu painel": base + "Dashboard",
        "Resgatar EDU": base + "Redeem",
      };
      const id = map[tabName];
      document.querySelectorAll(".web2-view").forEach((v) => v.classList.add("hidden"));
      const view = el(id);
      if (view) view.classList.remove("hidden");
      activateTab("plataforma");
    }
    function setOnchainControls() {
      ["web2Withdraw", "web2IdentitySubmit", "web2TokenPause", "web2TokenUnpause"].forEach((id) => {
        const control = el(id);
        if (!control) return;
        if (!onchainReady) {
          control.disabled = true;
          control.title = "modo onchain indisponível";
        } else if (id !== "web2Withdraw") {
          control.disabled = false;
          control.title = "";
        }
      });
    }

    function openGate() {
      el("loginGate").classList.remove("hidden");
    }
    function closeGate() {
      el("loginGate").classList.add("hidden");
    }

    function setLoggedIn(u) {
      localStorage.setItem(LS_USER, JSON.stringify(u));
      localStorage.setItem(LS_TOKEN, u.token);
      closeGate();
      document.getElementById("web2LoggedIn").classList.remove("hidden");
      document.getElementById("web2UserName").textContent = u.name || u.email;
      document.getElementById("web2UserRole").textContent = u.role;
      if (el("realUserName")) el("realUserName").textContent = "Olá, " + (u.name || u.email);
      if (el("realUserRole")) el("realUserRole").textContent = u.role;
      document
        .getElementById("web2PanelDirector")
        .classList.toggle("hidden", u.role !== "DIRECTOR");
      document.getElementById("web2PanelTeacher").classList.toggle("hidden", u.role !== "TEACHER");
      document.getElementById("web2PanelStudent").classList.toggle("hidden", u.role !== "STUDENT");
      renderRoleNav(u.role);
      activateTab("plataforma");
      refresh();
    }

    function setLoggedOut() {
      localStorage.removeItem(LS_TOKEN);
      localStorage.removeItem(LS_USER);
      activeRoleTab = {};
      document.getElementById("web2LoggedIn").classList.add("hidden");
      if (el("tabBar")) el("tabBar").innerHTML = "";
      openGate();
    }

    function activateTab(name) {
      document
        .querySelectorAll(".panel")
        .forEach((p) => p.classList.toggle("active", p.id === "tab-" + name));
    }

    async function refresh() {
      const u = user();
      if (!u) return;
      try {
        await checkBackend();
        renderRoleNav(u.role);
        if (u.role === "DIRECTOR") {
          await renderCourses();
          await renderIdentity();
          await renderRanking();
          await renderUsers();
          await renderAudit();
        }
        if (u.role === "TEACHER") {
          await renderAchSelects();
          await renderTeacherAchievements();
        }
        if (u.role === "STUDENT") {
          await renderStudentDashboard();
          await renderRewards();
          await renderOnchainBalance();
          await renderWithdrawState();
        }
      } catch (e) {
        toast("Plataforma: " + e.message, "error");
      }
    }

    async function renderCourses() {
      const courses = await api2.courses();
      const box = el("web2DirectorCourses");
      const enrollSel = el("web2EnrollCourse");
      enrollSel.innerHTML = courses
        .map((c) => `<option value="${c.id}">${esc(c.title)}</option>`)
        .join("");
      box.innerHTML =
        courses.length === 0
          ? '<p class="muted">Nenhuma turma ainda.</p>'
          : courses
              .map(
                (c) => `<div class="row">
                  <div><strong>${esc(c.title)}</strong>
                    <span class="muted">${esc(c.description || "")}</span></div>
                </div>`
              )
              .join("");
    }

    async function renderRanking() {
      const data = await api2.ranking();
      const list = data.ranking || [];
      el("web2RankingList").innerHTML =
        list.length === 0
          ? '<p class="muted">Nenhum aluno com XP ainda. O professor registra conquistas para gerar ranking.</p>'
          : list
              .map(
                (r) => `<div class="row">
                  <span class="pill violet">${r.position}º</span>
                  <span style="flex:1"><strong>${esc(r.name)}</strong> <span class="muted">${esc(
                    r.user_id
                  )}</span></span>
                  <span class="pill green">${r.xp} XP</span>
                </div>`
              )
              .join("");
    }

    async function renderUsers() {
      const box = el("web2UsersList");
      if (!box) return;
      try {
        const users = await api2.users();
        box.innerHTML = users.length
          ? users
              .map(
                (u) =>
                  `<div class="row"><strong>${esc(u.name || u.email)}</strong><span class="pill">${esc(u.role || "")}</span></div>`
              )
              .join("")
          : '<p class="muted">Nenhum usuário ainda.</p>';
      } catch (err) {
        box.innerHTML = '<p class="muted">Usuários indisponíveis.</p>';
      }
    }

    async function renderAudit() {
      const box = el("web2AuditList");
      if (!box) return;
      try {
        const entries = await api2.audit();
        box.innerHTML = entries.length
          ? entries
              .map(
                (a) =>
                  `<div class="assess-item"><strong>${esc(a.action || a.event_type || "Evento")}</strong></div>`
              )
              .join("")
          : '<p class="muted">Nenhum registro de auditoria ainda.</p>';
      } catch (err) {
        box.innerHTML = '<p class="muted">Auditoria indisponível.</p>';
      }
    }

    async function renderIdentity() {
      let html = '<p class="muted">Carregando…</p>';
      try {
        const users = await api2.users();
        const withIdentity = (users || []).filter((u) => u.identity_contract);
        html = withIdentity.length
          ? withIdentity
              .map(
                (u) => `<div class="row">
                  <div>
                    <strong>${esc(u.name || u.email || "")}</strong>
                    <span class="muted">${esc(u.identity_contract)}</span>
                    ${
                      u.is_verified_onchain
                        ? '<span class="pill green">verificado</span>'
                        : '<span class="pill amber">pendente</span>'
                    }
                  </div>
                  <button class="btn small" data-rm-identity="${u.id}">Remover</button>
                </div>`
              )
              .join("")
          : '<p class="muted">Nenhum aluno com identidade registrada.</p>';
      } catch (e) {
        html = '<p class="muted">Listagem indisponível (backend offline).</p>';
      }
      el("web2IdentityList").innerHTML = html;
      el("web2IdentityList")
        .querySelectorAll("[data-rm-identity]")
        .forEach((btn) => {
          btn.addEventListener("click", async () => {
            try {
              await api2.identityRemove(btn.dataset.rmIdentity);
              toast("Identidade removida", "ok");
              renderIdentity();
            } catch (err) {
              toast(err.message, "error");
            }
          });
        });
    }

    // ---- Professor: conquistas ----

    async function renderAchSelects() {
      const [students, courses] = await Promise.all([api2.students(), api2.courses()]);
      el("web2AchStudent").innerHTML =
        students.length === 0
          ? '<option value="">— nenhum aluno cadastrado —</option>'
          : students
              .map((s) => `<option value="${esc(s.id)}">${esc(s.name)} (${esc(s.email)})</option>`)
              .join("");
      el("web2AchCourse").innerHTML =
        '<option value="">Sem turma</option>' +
        courses.map((c) => `<option value="${esc(c.id)}">${esc(c.title)}</option>`).join("");
    }

    async function renderTeacherAchievements() {
      let html = '<p class="muted">Carregando…</p>';
      try {
        const list = await api2.teacherAchievements();
        html =
          list.length === 0
            ? '<p class="muted">Nenhuma conquista registrada ainda.</p>'
            : list
                .map(
                  (a) => `<div class="row">
                    <span class="pill violet">+${a.xp_awarded} XP</span>
                    <div style="flex:1"><strong>${esc(a.title)}</strong>
                      <span class="muted">${esc(a.course_title || "sem turma")} · ${new Date(
                        a.registered_at
                      ).toLocaleString("pt-BR")}</span></div>
                  </div>`
                )
                .join("");
      } catch (e) {
        html = '<p class="muted">Histórico indisponível (backend offline).</p>';
      }
      el("web2TeacherAchievements").innerHTML = html;
    }

    // ---- Aluno: painel espectador ----

    async function renderStudentDashboard() {
      el("web2AchievementsCards").innerHTML = '<p class="muted">Carregando…</p>';
      try {
        const d = await api2.dashboard();
        const m = d.metrics || {};
        el("web2Xp").textContent = Number(m.current_xp_points || 0).toLocaleString("pt-BR");
        el("web2XpPosition").textContent =
          "Temporada " +
          (m.season || 1) +
          " · " +
          (d.position || "—") +
          "º de " +
          (d.ranking_total || 0);
        const ach = d.achievements || [];
        el("web2AchievementsCards").innerHTML =
          ach.length === 0
            ? '<p class="muted">Nenhuma conquista ainda. Seu professor vai registrar aqui.</p>'
            : ach
                .map(
                  (a) => `<div class="assess-item">
                    <div><span class="pill violet">+${a.xp_awarded} XP</span> ${esc(a.title)}</div>
                    <div class="muted">${esc(a.course_title || "sem turma")} · ${new Date(
                      a.registered_at
                    ).toLocaleString("pt-BR")}</div>
                  </div>`
                )
                .join("");
      } catch (e) {
        el("web2Xp").textContent = "—";
        el("web2XpPosition").textContent = "—";
        el("web2AchievementsCards").innerHTML =
          '<p class="muted">Painel indisponível (backend offline).</p>';
      }
    }

    async function renderWithdrawState() {
      try {
        const d = await api2.dashboard();
        const bal = Number(d.metrics.tokens_rewarded_balance || 0);
        const btn = el("web2Withdraw");
        btn.disabled = bal <= 0 || !onchainReady;
        el("web2Balance").textContent = fmtEdu(bal);
        const hints = [];
        if (bal <= 0) {
          hints.push(
            "Sem saldo liberado — o crédito é distribuído aos 5 primeiros do ranking no fechamento do ciclo."
          );
        } else {
          if (!d.wallet_address) hints.push("Vincule sua carteira para resgatar.");
          if (!d.is_verified_onchain)
            hints.push("A Diretoria precisa aprovar sua identidade ERC-3643 antes do resgate.");
        }
        el("web2WithdrawHint").textContent = hints.join(" ");
      } catch (e) {
        el("web2Withdraw").disabled = true;
      }
    }

    async function renderRewards() {
      let html = '<p class="muted">Carregando…</p>';
      try {
        const list = await api2.rewards();
        html =
          Array.isArray(list) && list.length
            ? list
                .map(
                  (r) => `<div class="row">
                  <div style="flex:1">
                    <strong>Ciclo ${esc(r.season || "")}</strong>
                    <span class="muted">${new Date(r.closed_at).toLocaleString("pt-BR")}</span>
                    ${r.withdrawn_tx ? `<p class="muted hash">tx ${esc(r.withdrawn_tx)}</p>` : ""}
                  </div>
                  <span class="pill ${r.is_withdrawn ? "green" : "amber"}">${
                    r.is_withdrawn ? "resgatada" : "pendente"
                  } ${fmtEdu(r.amount || 0)}</span>
                </div>`
                )
                .join("")
            : '<p class="muted">Nenhum prêmio de ciclo ainda. O Top 5 do ranking é premiado a cada fechamento.</p>';
      } catch (e) {
        html = '<p class="muted">Histórico indisponível (backend offline).</p>';
      }
      el("web2RewardsList").innerHTML = html;
    }

    async function renderOnchainBalance() {
      try {
        const bal = await api2.onchainBalance();
        el("web2OnchainBalance").textContent = fmtEdu(bal.balance);
      } catch (e) {
        el("web2OnchainBalance").textContent = "— (backend offline)";
      }
    }

    function esc(s) {
      return String(s == null ? "" : s).replace(
        /[&<>"']/g,
        (c) =>
          ({
            "&": "&amp;",
            "<": "&lt;",
            ">": "&gt;",
            '"': "&quot;",
            "'": "&#39;",
          })[c]
      );
    }

    async function checkBackend() {
      const setBadge = (id, text, cls) => {
        const b = el(id);
        if (b) {
          b.textContent = text;
          b.className = "pill " + cls;
        }
      };
      try {
        const res = await fetch((window.WEB2_API_BASE || "http://localhost:3000") + "/health");
        const up = res.ok;
        if (up) {
          const health = await res.json();
          onchainReady = health.onchainReady === true;
          const bootstrap = el("web2BootstrapCard");
          if (bootstrap) bootstrap.classList.toggle("hidden", health.bootstrapOpen !== true);
          setOnchainControls();
          setBadge("web2BackendStatus", "backend conectado", "green");
          setBadge("web2BackendStatusPlataforma", "backend conectado", "green");
        } else {
          showOffline();
          setBadge("web2BackendStatus", "sem backend — rodando demo onchain", "amber");
          setBadge("web2BackendStatusPlataforma", "sem backend — rodando demo onchain", "amber");
        }
      } catch (e) {
        showOffline();
        setBadge("web2BackendStatus", "backend offline — demo onchain disponível", "amber");
        setBadge(
          "web2BackendStatusPlataforma",
          "backend offline — demo onchain disponível",
          "amber"
        );
      }
    }

    function showOffline() {
      const overlay = el("backendOffline");
      if (user()) {
        toast("Backend indisponível. Tente novamente em instantes.", "error");
      } else if (overlay) {
        overlay.classList.remove("hidden");
      }
    }

    function wire() {
      const loginForm = document.getElementById("web2LoginForm");
      if (!loginForm) return;
      loginForm.addEventListener("submit", async (e) => {
        e.preventDefault();
        try {
          const data = await api2.login(
            document.getElementById("web2LoginEmail").value,
            document.getElementById("web2LoginPass").value
          );
          setLoggedIn({
            token: data.token,
            name: data.name || data.email,
            email: data.email,
            role: data.role,
          });
          toast("Bem-vindo(a), " + (data.name || data.email), "ok");
        } catch (err) {
          toast(err.message, "error");
        }
      });
      document.getElementById("web2BootstrapForm").addEventListener("submit", async (e) => {
        e.preventDefault();
        try {
          await api2.register({
            name: document.getElementById("web2BootstrapName").value,
            email: document.getElementById("web2BootstrapEmail").value,
            password: document.getElementById("web2BootstrapPass").value,
            role: "DIRECTOR",
          });
          toast("Diretoria criada — faça login", "ok");
        } catch (err) {
          toast(err.message, "error");
        }
      });
      document.getElementById("web2Logout").addEventListener("click", () => setLoggedOut());
      const logoutTop = el("web2LogoutTop");
      if (logoutTop) logoutTop.addEventListener("click", () => setLoggedOut());
      document.getElementById("web2CreateUserForm").addEventListener("submit", async (e) => {
        e.preventDefault();
        try {
          await api2.register({
            name: document.getElementById("web2UserNameInput").value,
            email: document.getElementById("web2UserEmailInput").value,
            password: document.getElementById("web2UserPassInput").value,
            role: document.getElementById("web2UserRoleInput").value,
          });
          toast("Usuário criado", "ok");
        } catch (err) {
          toast(err.message, "error");
        }
      });
      document.getElementById("web2CreateCourseForm").addEventListener("submit", async (e) => {
        e.preventDefault();
        try {
          await api2.createCourse(
            document.getElementById("web2CourseTitle").value,
            document.getElementById("web2CourseDesc").value
          );
          toast("Turma criada", "ok");
          renderCourses();
        } catch (err) {
          toast(err.message, "error");
        }
      });
      document.getElementById("web2EnrollForm").addEventListener("submit", async (e) => {
        e.preventDefault();
        try {
          await api2.enroll(
            document.getElementById("web2EnrollCourse").value,
            document.getElementById("web2EnrollUser").value,
            document.getElementById("web2EnrollRole").value
          );
          toast("Matrícula registrada", "ok");
        } catch (err) {
          toast(err.message, "error");
        }
      });
      document.getElementById("web2CreateAchievementForm").addEventListener("submit", async (e) => {
        e.preventDefault();
        try {
          const courseId = document.getElementById("web2AchCourse").value || null;
          await api2.createAchievement({
            student_id: document.getElementById("web2AchStudent").value,
            course_id: courseId,
            title: document.getElementById("web2AchTitle").value,
            xp: Number(document.getElementById("web2AchXp").value),
          });
          toast("Conquista registrada", "ok");
          renderTeacherAchievements();
          renderAchSelects();
        } catch (err) {
          toast(err.message, "error");
        }
      });
      document.getElementById("web2CycleClose").addEventListener("click", async () => {
        try {
          const r = await api2.cycleClose();
          toast("Ciclo fechado: " + (r.awards || []).length + " premiado(s)", "ok");
          renderRanking();
        } catch (err) {
          toast(err.message, "error");
        }
      });
      document.getElementById("web2NonceBtn").addEventListener("click", async () => {
        try {
          const n = await api2.nonce(document.getElementById("web2WalletAddr").value.trim());
          toast("Desafio: " + n.nonce, "ok");
          window.__web2Nonce = n.nonce;
        } catch (err) {
          toast(err.message, "error");
        }
      });
      document.getElementById("web2LinkWalletForm").addEventListener("submit", async (e) => {
        e.preventDefault();
        try {
          await api2.linkWallet({
            address: document.getElementById("web2WalletAddr").value.trim(),
            nonce: window.__web2Nonce || "",
            signature: document.getElementById("web2WalletSignature").value.trim(),
          });
          toast("Carteira vinculada", "ok");
        } catch (err) {
          toast(err.message, "error");
        }
      });
      document.getElementById("web2Withdraw").addEventListener("click", async () => {
        try {
          const r = await api2.withdraw();
          toast("Resgate on-chain: " + r.txHash, "ok");
          renderWithdrawState();
          renderRewards();
        } catch (err) {
          toast(err.message, "error");
        }
      });
      const retry = el("retryBackend");
      if (retry) retry.addEventListener("click", () => window.location.reload());
      document.getElementById("web2IdentityForm").addEventListener("submit", async (e) => {
        e.preventDefault();
        try {
          const r = await api2.identityRegister(document.getElementById("web2IdentityUser").value);
          toast("Identidade registrada: " + r.identity_contract, "ok");
          renderIdentity();
        } catch (err) {
          toast(err.message, "error");
        }
      });
      document.getElementById("web2TokenPause").addEventListener("click", async () => {
        try {
          const r = await api2.tokenPause();
          toast("Token pausado: " + r.txHash, "ok");
        } catch (err) {
          toast(err.message, "error");
        }
      });
      document.getElementById("web2TokenUnpause").addEventListener("click", async () => {
        try {
          const r = await api2.tokenUnpause();
          toast("Token retomado: " + r.txHash, "ok");
        } catch (err) {
          toast(err.message, "error");
        }
      });
    }

    function init() {
      wire();
      if (APP_DEMO) {
        el("loginGate").classList.add("hidden");
        return;
      }
      const u = user();
      if (u && u.token) {
        setLoggedIn(u);
      } else {
        setLoggedOut();
      }
      if (!u || !u.token) checkBackend();
    }

    return { init, api: api2, refresh, health: checkBackend };
  })();

  // ============================================================ INIT
  if (APP_DEMO) {
    // Sem backend, a aba da plataforma Web2 fica vazia: abre direto no simulador.
    const platformTab = document.querySelector('#demoTabBar [data-tab="plataforma"]');
    if (platformTab) platformTab.remove();
    wire();
    renderAll();
    const dashTab = document.querySelector('#demoTabBar [data-tab="dashboard"]');
    if (dashTab) dashTab.click();
  } else if ($("demoTabBar")) {
    $("demoTabBar").classList.add("hidden");
  }
  web2.init();

  // Hook para testes headless (scripts/smoke-frontend.js, scripts/smoke-web2.js)
  window.__educa = {
    api,
    web2,
    ADDRS,
    setCurrent: (a) => {
      current = a;
    },
    getState: () => (demo ? demo.data : null),
  };
})();
