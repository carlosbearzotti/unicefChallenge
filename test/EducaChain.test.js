import { expect } from "chai";
import { network } from "hardhat";

const { ethers, networkHelpers } = await network.create();

async function advanceDays(days) {
  await networkHelpers.time.increase(days * 24 * 60 * 60);
}

describe("EducaChain", function () {
  let EduToken, token, EducaChain, edu;
  let identityRegistry;
  let owner, school, teacher, guardian, studentA, studentB, studentC, other, stranger;

  // TOPIC_1 = ALUNO_ATIVO, TOPIC_2 = APROVADO_KYC (emissor confiável: owner/Diretoria)
  async function registerIdentity(wallet) {
    const ONCHAINID = await ethers.getContractFactory("ONCHAINID");
    const id = await ONCHAINID.deploy();
    await id.waitForDeployment();
    await id.addClaim(1, 1, owner.address, "0x", "0x", ""); // ALUNO_ATIVO
    await id.addClaim(2, 1, owner.address, "0x", "0x", ""); // APROVADO_KYC
    await identityRegistry.registerIdentity(wallet.address, await id.getAddress());
  }

  beforeEach(async function () {
    [owner, school, teacher, guardian, studentA, studentB, studentC, other, stranger] =
      await ethers.getSigners();

    // Stack ERC-3643: tópicos, emissores confiáveis e registro de identidade
    const ClaimTopicsRegistry = await ethers.getContractFactory("ClaimTopicsRegistry");
    const claimTopics = await ClaimTopicsRegistry.deploy();
    await claimTopics.waitForDeployment();
    await claimTopics.addClaimTopic(1);
    await claimTopics.addClaimTopic(2);

    const TrustedIssuersRegistry = await ethers.getContractFactory("TrustedIssuersRegistry");
    const trustedIssuers = await TrustedIssuersRegistry.deploy();
    await trustedIssuers.waitForDeployment();
    await trustedIssuers.addTrustedIssuer(owner.address, [1, 2]);

    const IdentityRegistry = await ethers.getContractFactory("IdentityRegistry");
    identityRegistry = await IdentityRegistry.deploy();
    await identityRegistry.waitForDeployment();
    await identityRegistry.setClaimTopicsRegistry(await claimTopics.getAddress());
    await identityRegistry.setTrustedIssuersRegistry(await trustedIssuers.getAddress());

    EduToken = await ethers.getContractFactory("EduToken");
    token = await EduToken.deploy();
    await token.waitForDeployment();
    await token.setIdentityRegistry(await identityRegistry.getAddress());

    EducaChain = await ethers.getContractFactory("EducaChain");
    edu = await EducaChain.deploy(await token.getAddress());
    await edu.waitForDeployment();
    await edu.setIdentityRegistry(await identityRegistry.getAddress());
    await token.setMinter(await edu.getAddress());

    // Identidades verificadas de quem recebe/transfere EDU
    for (const wallet of [studentA, studentB, studentC, other]) {
      await registerIdentity(wallet);
    }

    await edu.addSchool(school.address);
    await edu.connect(school).registerTeacher(teacher.address);

    // Identidade: alunos registrados sob o responsável (dono) — anti-sybil
    await edu.registerStudent(studentA.address, owner.address);
    await edu.registerStudent(studentB.address, owner.address);
    await edu.registerStudent(studentC.address, owner.address);
  });

  describe("Gestão", function () {
    it("permite ao dono cadastrar/remover escolas", async function () {
      expect(await edu.schools(school.address)).to.equal(true);
      await edu.removeSchool(school.address);
      expect(await edu.schools(school.address)).to.equal(false);
    });

    it("restringe operações de escola a endereços autorizados", async function () {
      await expect(edu.connect(studentA).registerTeacher(other.address)).to.be.revertedWith(
        "EducaChain: somente escolas"
      );
    });

    it("não registra professor duplicado", async function () {
      await expect(edu.connect(school).registerTeacher(teacher.address)).to.be.revertedWith(
        "professor ja cadastrado"
      );
    });

    it("não cria módulo com professor não cadastrado", async function () {
      await expect(
        edu.connect(school).createModule("Matemática", other.address)
      ).to.be.revertedWith("professor nao cadastrado");
    });

    it("rejeita título de módulo muito longo", async function () {
      const longTitle = "x".repeat(101);
      await expect(edu.connect(school).createModule(longTitle, teacher.address)).to.be.revertedWith(
        "titulo muito longo"
      );
    });

    it("desativar professor desativa os módulos que ele ministra", async function () {
      await edu.connect(school).createModule("Matemática Básica", teacher.address);
      await edu.connect(school).deactivateTeacher(teacher.address);
      expect((await edu.modules(1)).active).to.equal(false);
    });
  });

  describe("Identidade e anti-sybil", function () {
    it("registra aluno com responsável", async function () {
      const s = await edu.students(studentA.address);
      expect(s.active).to.equal(true);
      expect(s.guardian).to.equal(owner.address);
      expect(await edu.guardianStudentCount(owner.address)).to.equal(3);
    });

    it("rejeita responsável que não é ator conhecido", async function () {
      await expect(edu.registerStudent(other.address, stranger.address)).to.be.revertedWith(
        "responsavel deve ser ator conhecido"
      );
    });

    it("rejeita responsável igual ao aluno", async function () {
      await expect(edu.registerStudent(stranger.address, stranger.address)).to.be.revertedWith(
        "responsavel deve ser outro endereco"
      );
    });

    it("rejeita aluno já registrado", async function () {
      await expect(edu.registerStudent(studentA.address, owner.address)).to.be.revertedWith(
        "aluno ja registrado"
      );
    });

    it("limita alunos por responsável (anti-sybil)", async function () {
      await expect(edu.registerStudent(stranger.address, owner.address)).to.be.revertedWith(
        "limite de alunos por responsavel"
      );
    });

    it("aluno não registrado não participa da trilha", async function () {
      await edu.connect(school).createModule("Matemática Básica", teacher.address);
      await expect(edu.connect(other).enroll(1)).to.be.revertedWith("aluno nao registrado");
    });
  });

  describe("Trilha do aluno", function () {
    beforeEach(async function () {
      await edu.connect(school).createModule("Matemática Básica", teacher.address);
    });

    it("inscreve aluno no módulo", async function () {
      await edu.connect(studentA).enroll(1);
      expect(await edu.getEnrolledCount(studentA.address)).to.equal(1);
      expect(await edu.getEnrolledModule(studentA.address, 0)).to.equal(1);
    });

    it("não permite matrícula duplicada", async function () {
      await edu.connect(studentA).enroll(1);
      await expect(edu.connect(studentA).enroll(1)).to.be.revertedWith("ja matriculado");
    });

    it("emite certificado NFT e recompensa EDU na conclusão", async function () {
      await edu.connect(studentA).enroll(1);
      await edu.connect(studentA).completeModule(1);

      const certificateId = ethers.keccak256(
        ethers.solidityPacked(["uint256", "address"], [1, studentA.address])
      );

      expect(await edu.hasCompleted(studentA.address, 1)).to.equal(true);
      expect(await edu.balanceOf(studentA.address, certificateId)).to.equal(1);
      expect(await token.balanceOf(studentA.address)).to.equal(await edu.rewardPerCompletion());
      expect(await edu.verifyCertificate(studentA.address, 1)).to.equal(true);
    });

    it("impede concluir sem matrícula", async function () {
      await expect(edu.connect(studentA).completeModule(1)).to.be.revertedWith("nao matriculado");
    });

    it("impede concluir duas vezes", async function () {
      await edu.connect(studentA).enroll(1);
      await edu.connect(studentA).completeModule(1);
      await expect(edu.connect(studentA).completeModule(1)).to.be.revertedWith("ja concluiu");
    });
  });

  describe("Controle de qualidade", function () {
    beforeEach(async function () {
      await edu.connect(school).createModule("Leitura e Alfabetização", teacher.address);
      await edu.connect(studentA).enroll(1);
      await edu.connect(studentA).completeModule(1);
    });

    it("registra avaliação e atualiza média do professor", async function () {
      await edu.connect(studentA).assessQuality(1, 5, "Aula excelente!");

      const q = await edu.getTeacherQuality(teacher.address);
      expect(q.count).to.equal(1);
      expect(q.average).to.equal(5);

      const s = await edu.getModuleStats(1);
      expect(s.assessmentCount).to.equal(1);
      expect(s.averageRating).to.equal(5);
    });

    it("rejeita notas fora de 1 a 5", async function () {
      await expect(edu.connect(studentA).assessQuality(1, 0, "x")).to.be.revertedWith(
        "nota deve estar entre 1 e 5"
      );
      await expect(edu.connect(studentA).assessQuality(1, 6, "x")).to.be.revertedWith(
        "nota deve estar entre 1 e 5"
      );
    });

    it("rejeita comentário muito longo", async function () {
      await expect(edu.connect(studentA).assessQuality(1, 5, "x".repeat(281))).to.be.revertedWith(
        "comentario muito longo"
      );
    });

    it("impede avaliar sem ter concluído o módulo", async function () {
      await expect(edu.connect(studentB).assessQuality(1, 3, "x")).to.be.revertedWith(
        "conclua o modulo antes de avaliar"
      );
    });

    it("impede avaliar duas vezes o mesmo módulo", async function () {
      await edu.connect(studentA).assessQuality(1, 4, "boa");
      await expect(edu.connect(studentA).assessQuality(1, 5, "dms")).to.be.revertedWith(
        "avaliacao ja enviada"
      );
    });

    it("calcula média agregada com múltiplas avaliações", async function () {
      await edu.connect(studentA).assessQuality(1, 3, "ok");
      await edu.connect(studentB).enroll(1);
      await edu.connect(studentB).completeModule(1);
      await edu.connect(studentB).assessQuality(1, 5, "top");

      const q = await edu.getTeacherQuality(teacher.address);
      expect(q.count).to.equal(2);
      expect(q.average).to.equal(4); // (3 + 5) / 2
    });

    it("encerra a janela de avaliação após 30 dias", async function () {
      await advanceDays(31);
      await expect(edu.connect(studentA).assessQuality(1, 5, "tarde demais")).to.be.revertedWith(
        "janela de avaliacao encerrada"
      );
    });
  });

  describe("Incentivos EDU (token)", function () {
    beforeEach(async function () {
      await edu.connect(school).createModule("Ciências", teacher.address);
      await edu.connect(studentA).enroll(1);
      await edu.connect(studentA).completeModule(1);
    });

    it("converte EDU em token ERC-20 com 18 casas", async function () {
      expect(await token.name()).to.equal("EduToken");
      expect(await token.symbol()).to.equal("EDU");
      expect(await token.decimals()).to.equal(18);
      expect(await token.balanceOf(studentA.address)).to.equal(await edu.rewardPerCompletion());
    });

    it("permite transferir EDU entre carteiras", async function () {
      const before = await token.balanceOf(studentA.address);
      await token.connect(studentA).transfer(other.address, ethers.parseEther("4"));
      expect(await token.balanceOf(studentA.address)).to.equal(before - ethers.parseEther("4"));
      expect(await token.balanceOf(other.address)).to.equal(ethers.parseEther("4"));
    });

    it("impede transferência maior que o saldo", async function () {
      await expect(
        token.connect(studentA).transfer(other.address, ethers.parseEther("100"))
      ).to.be.revertedWithCustomError(token, "ERC20InsufficientBalance");
    });

    it("faucet do dono concede EDU via token", async function () {
      await edu.grantEdu(other.address, ethers.parseEther("5"));
      expect(await token.balanceOf(other.address)).to.equal(ethers.parseEther("5"));
    });

    it("somente o minter (EducaChain) pode cunhar EDU", async function () {
      await expect(token.connect(other).mint(other.address, 1)).to.be.revertedWith(
        "EduToken: nao autorizado"
      );
    });

    it("respeita o teto de emissão do token", async function () {
      await token.setMinter(other.address);
      const remaining = (await token.MAX_SUPPLY()) - (await token.totalSupply());
      await token.connect(other).mint(studentA.address, remaining);
      await expect(token.connect(other).mint(studentA.address, 1)).to.be.revertedWith(
        "EduToken: limite de emissao"
      );
    });
  });

  describe("Transparência", function () {
    it("emite eventos de todas as ações", async function () {
      await edu.connect(school).createModule("História", teacher.address);
      await edu.connect(studentA).enroll(1);

      await expect(edu.connect(studentA).completeModule(1))
        .to.emit(edu, "ModuleCompleted")
        .withArgs(
          studentA.address,
          1,
          ethers.keccak256(ethers.solidityPacked(["uint256", "address"], [1, studentA.address])),
          await edu.rewardPerCompletion()
        );

      await expect(edu.connect(studentA).assessQuality(1, 4, "ótimo"))
        .to.emit(edu, "QualityAssessed")
        .withArgs(1, studentA.address, 4, "ótimo");
    });

    it("armazena metadados do certificado onchain", async function () {
      await edu.connect(school).createModule("História", teacher.address);
      await edu.connect(studentA).enroll(1);
      await edu.connect(studentA).completeModule(1);

      const certificateId = ethers.keccak256(
        ethers.solidityPacked(["uint256", "address"], [1, studentA.address])
      );
      const meta = await edu.certificateMeta(certificateId);
      expect(meta).to.include('"moduleId":1');
      expect(meta).to.include('"title":"História"');
    });

    it("registra auditoria onchain de ações sensíveis", async function () {
      const count = await edu.getAuditCount();
      const a1 = await edu.getAudit(1);
      expect(a1.action).to.equal("ESCOLA_CADASTRADA");
      expect(a1.actor).to.equal(owner.address);

      const a2 = await edu.getAudit(2);
      expect(a2.action).to.equal("PROFESSOR_CADASTRADO");
      expect(a2.actor).to.equal(school.address);

      const a3 = await edu.getAudit(3);
      expect(a3.action).to.equal("ALUNO_CADASTRADO");
      expect(a3.actor).to.equal(owner.address);
      expect(count).to.equal(5); // addSchool + registerTeacher + 3 registros de aluno
    });
  });

  describe("Due process do certificado", function () {
    beforeEach(async function () {
      await edu.connect(school).createModule("Matemática Básica", teacher.address);
      await edu.connect(studentA).enroll(1);
      await edu.connect(studentA).completeModule(1);
    });

    it("status é ativo antes de qualquer revogação", async function () {
      expect(await edu.getCertificateStatus(studentA.address, 1)).to.equal(1);
      expect(await edu.verifyCertificate(studentA.address, 1)).to.equal(true);
    });

    it("solicitar revogação coloca o certificado em APELO (3)", async function () {
      await edu.connect(school).requestRevocation(studentA.address, 1);
      expect(await edu.getCertificateStatus(studentA.address, 1)).to.equal(3);
    });

    it("aluno pode apelar dentro da janela e voltar ao status ativo", async function () {
      await edu.connect(school).requestRevocation(studentA.address, 1);
      await advanceDays(1);
      await edu.connect(studentA).appealRevocation(studentA.address, 1);
      expect(await edu.getCertificateStatus(studentA.address, 1)).to.equal(1);
      expect(await edu.verifyCertificate(studentA.address, 1)).to.equal(true);
    });

    it("após a janela de apelo a revogação se torna definitiva", async function () {
      await edu.connect(school).requestRevocation(studentA.address, 1);
      await advanceDays(8);
      await edu.connect(school).finalizeRevocation(studentA.address, 1);
      expect(await edu.getCertificateStatus(studentA.address, 1)).to.equal(2);
      // bug corrigido: verificação considera o status público
      expect(await edu.verifyCertificate(studentA.address, 1)).to.equal(false);
    });

    it("não aceita apelo após a janela", async function () {
      await edu.connect(school).requestRevocation(studentA.address, 1);
      await advanceDays(8);
      await expect(edu.connect(studentA).appealRevocation(studentA.address, 1)).to.be.revertedWith(
        "janela de apelo encerrada"
      );
    });

    it("não finaliza a revogação antes da janela", async function () {
      await edu.connect(school).requestRevocation(studentA.address, 1);
      await advanceDays(1);
      await expect(edu.connect(school).finalizeRevocation(studentA.address, 1)).to.be.revertedWith(
        "janela de apelo ainda aberta"
      );
    });

    it("somente a escola criadora do módulo solicita revogação", async function () {
      await edu.addSchool(other.address);
      await expect(edu.connect(other).requestRevocation(studentA.address, 1)).to.be.revertedWith(
        "somente a escola do modulo"
      );
    });

    it("certificado expira após o período de validade (4)", async function () {
      await advanceDays(366);
      expect(await edu.getCertificateStatus(studentA.address, 1)).to.equal(4);
      expect(await edu.verifyCertificate(studentA.address, 1)).to.equal(false);
    });

    it("revogação gera registro de auditoria", async function () {
      await edu.connect(school).requestRevocation(studentA.address, 1);
      await advanceDays(8);
      await edu.connect(school).finalizeRevocation(studentA.address, 1);
      const count = await edu.getAuditCount();
      const last = await edu.getAudit(count);
      expect(last.action).to.equal("CERTIFICADO_REVOGADO");
      expect(last.actor).to.equal(school.address);
    });
  });

  describe("Bônus de qualidade", function () {
    const bonus = ethers.parseEther("2");
    const reward = ethers.parseEther("10");

    async function completeAndAssess(signer, moduleId, rating) {
      await edu.connect(signer).enroll(moduleId);
      await edu.connect(signer).completeModule(moduleId);
      await edu.connect(signer).assessQuality(moduleId, rating, "avaliação");
    }

    it("sem nota média suficiente, conclui sem bônus", async function () {
      await edu.connect(school).createModule("Ciências", teacher.address);
      await completeAndAssess(studentA, 1, 2); // 1 avaliação, média 2
      await edu.connect(studentB).enroll(1);
      await edu.connect(studentB).completeModule(1);
      expect(await token.balanceOf(studentB.address)).to.equal(reward); // só recompensa base
    });

    it("com nota média >= 4 e >= 2 avaliações recentes, paga bônus", async function () {
      await edu.connect(school).createModule("Ciências", teacher.address);
      await completeAndAssess(studentA, 1, 4);
      await completeAndAssess(studentB, 1, 5); // média 4.5, 2 avaliações

      await edu.connect(studentC).enroll(1);
      await expect(edu.connect(studentC).completeModule(1))
        .to.emit(edu, "QualityBonusPaid")
        .withArgs(studentC.address, 1, bonus);

      expect(await token.balanceOf(studentC.address)).to.equal(reward + bonus);
    });

    it("avaliações antigas (fora da janela) não geram bônus", async function () {
      await edu.connect(school).createModule("Ciências", teacher.address);
      await completeAndAssess(studentA, 1, 5);
      await completeAndAssess(studentB, 1, 5);
      await advanceDays(31); // avaliações ficam fora da janela de 30 dias

      await edu.connect(studentC).enroll(1);
      await edu.connect(studentC).completeModule(1);
      expect(await token.balanceOf(studentC.address)).to.equal(reward); // sem bônus
    });

    it("recompensa base continua emitindo ModuleCompleted", async function () {
      await edu.connect(school).createModule("Ciências", teacher.address);
      await completeAndAssess(studentA, 1, 5);
      await completeAndAssess(studentB, 1, 5);
      await edu.connect(studentC).enroll(1);
      await expect(edu.connect(studentC).completeModule(1))
        .to.emit(edu, "ModuleCompleted")
        .withArgs(studentC.address, 1, await edu.getCertificateId(1, studentC.address), reward);
    });
  });
});
