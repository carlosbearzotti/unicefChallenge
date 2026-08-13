import { expect } from "chai";
import { network } from "hardhat";

const { ethers } = await network.create();

// Utilitário para assinar meta-transações EIP-712 (mesma estrutura do contrato).
const META_TX_TYPE = [
  { name: "from", type: "address" },
  { name: "nonce", type: "uint256" },
  { name: "expiry", type: "uint256" },
  { name: "functionSignature", type: "bytes" },
];

const DOMAIN_TYPE = [
  { name: "name", type: "string" },
  { name: "version", type: "string" },
  { name: "chainId", type: "uint256" },
  { name: "verifyingContract", type: "address" },
];

async function buildMetaTx(edu, from, data, overrides = {}) {
  const nonce = overrides.nonce !== undefined ? overrides.nonce : await edu.nonces(from);
  const expiry =
    overrides.expiry !== undefined
      ? overrides.expiry
      : (await ethers.provider.getBlock("latest")).timestamp + 3600;
  const chainId = (await ethers.provider.getNetwork()).chainId;
  const domain = {
    name: "EducaChain",
    version: "1",
    chainId,
    verifyingContract: await edu.getAddress(),
  };
  return { metaTx: { from, nonce, expiry, functionSignature: data }, domain };
}

describe("EIP-712 meta-transações (gasless)", function () {
  let token, edu;
  let owner, school, teacher, studentA, studentB;
  let identityRegistry;

  async function registerIdentity(wallet) {
    const ONCHAINID = await ethers.getContractFactory("ONCHAINID");
    const id = await ONCHAINID.deploy();
    await id.waitForDeployment();
    await id.addClaim(1, 1, owner.address, "0x", "0x", "");
    await id.addClaim(2, 1, owner.address, "0x", "0x", "");
    await identityRegistry.registerIdentity(wallet.address, await id.getAddress());
  }

  beforeEach(async function () {
    [owner, school, teacher, studentA, studentB] = await ethers.getSigners();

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

    const EduToken = await ethers.getContractFactory("EduToken");
    token = await EduToken.deploy();
    await token.waitForDeployment();
    await token.setIdentityRegistry(await identityRegistry.getAddress());

    const EducaChain = await ethers.getContractFactory("EducaChain");
    edu = await EducaChain.deploy(await token.getAddress());
    await edu.waitForDeployment();
    await edu.setIdentityRegistry(await identityRegistry.getAddress());
    await token.setMinter(await edu.getAddress());

    for (const w of [studentA, studentB]) await registerIdentity(w);

    await edu.addSchool(school.address);
    await edu.connect(school).registerTeacher(teacher.address);
    await edu.registerStudent(studentA.address, owner.address);
    await edu.registerStudent(studentB.address, owner.address);
  });

  it("expõe o domínio EIP-712 e nonces por carteira", async function () {
    const expectedDomain = keccakOf(
      "EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)"
    );
    expect(await edu.EIP712_DOMAIN_TYPEHASH()).to.equal(expectedDomain);
    expect(await edu.nonces(studentA.address)).to.equal(0);
    const chainId = (await ethers.provider.getNetwork()).chainId;
    const verifyingContract = await edu.getAddress();
    const expected = ethers.solidityPackedKeccak256(
      ["bytes32", "bytes32", "bytes32", "bytes32", "uint256", "address"],
      [
        expectedDomain,
        ethers.id("EducaChain"),
        ethers.id("1"),
        ethers.ZeroHash,
        chainId,
        verifyingContract,
      ]
    );
    // domainSeparatorV4 usa abi.encode dos campos (string name/version), por isso validamos via ethers.TypedDataEncoder
    const sep = await edu.domainSeparatorV4();
    const computed = ethers.TypedDataEncoder.hashDomain({
      name: "EducaChain",
      version: "1",
      chainId,
      verifyingContract,
    });
    expect(sep).to.equal(computed);
  });

  it("aluno conclui módulo via meta-transação (gas pago por outro)", async function () {
    await edu.connect(school).createModule("Matemática", teacher.address);
    await edu.connect(studentA).enroll(1); // matrícula direta (sem gasless) ok

    const data = edu.interface.encodeFunctionData("completeModule", [1]);
    const { metaTx, domain } = await buildMetaTx(edu, studentA.address, data);
    const signature = await studentA.signTypedData(
      domain,
      { MetaTransaction: META_TX_TYPE },
      metaTx
    );
    const { v, r, s } = ethers.Signature.from(signature);

    // O relayer (school) submete e paga o gás
    await edu.connect(school).executeMetaTransaction(metaTx, v, r, s);

    expect(await edu.hasCompleted(studentA.address, 1)).to.equal(true);
    expect(await token.balanceOf(studentA.address)).to.equal(await edu.rewardPerCompletion());
    expect(await edu.nonces(studentA.address)).to.equal(1);
  });

  it("escola cria módulo via meta-transação", async function () {
    const data = edu.interface.encodeFunctionData("createModule", ["História", teacher.address]);
    const { metaTx, domain } = await buildMetaTx(edu, school.address, data);
    const signature = await school.signTypedData(domain, { MetaTransaction: META_TX_TYPE }, metaTx);
    const { v, r, s } = ethers.Signature.from(signature);

    await edu.connect(studentA).executeMetaTransaction(metaTx, v, r, s);
    const m = await edu.modules(1);
    expect(m.title).to.equal("História");
    expect(m.creator).to.equal(school.address);
  });

  it("rejeita nonce reutilizado (anti-replay)", async function () {
    const fresh = "0x00000000000000000000000000000000000000F1";
    const data = edu.interface.encodeFunctionData("registerStudent", [fresh, owner.address]);
    const { metaTx, domain } = await buildMetaTx(edu, owner.address, data, { nonce: 0 });
    const signature = await owner.signTypedData(domain, { MetaTransaction: META_TX_TYPE }, metaTx);
    const { v, r, s } = ethers.Signature.from(signature);

    await edu.executeMetaTransaction(metaTx, v, r, s);
    await expect(edu.executeMetaTransaction(metaTx, v, r, s)).to.be.revertedWith("nonce invalido");
  });

  it("rejeita assinatura de carteira diferente (falsificação)", async function () {
    const data = edu.interface.encodeFunctionData("enroll", [1]);
    const { metaTx, domain } = await buildMetaTx(edu, studentA.address, data);
    const signature = await studentB.signTypedData(
      domain,
      { MetaTransaction: META_TX_TYPE },
      metaTx
    );
    const { v, r, s } = ethers.Signature.from(signature);

    await expect(edu.executeMetaTransaction(metaTx, v, r, s)).to.be.revertedWith(
      "assinatura invalida"
    );
  });

  it("rejeita meta-tx expirada", async function () {
    const data = edu.interface.encodeFunctionData("enroll", [1]);
    const { metaTx, domain } = await buildMetaTx(edu, studentA.address, data, {
      expiry: (await ethers.provider.getBlock("latest")).timestamp - 1,
    });
    const signature = await studentA.signTypedData(
      domain,
      { MetaTransaction: META_TX_TYPE },
      metaTx
    );
    const { v, r, s } = ethers.Signature.from(signature);

    await expect(edu.executeMetaTransaction(metaTx, v, r, s)).to.be.revertedWith(
      "meta-tx expirada"
    );
  });

  it("propaga o motivo de reverte interno (ex.: aluno não matriculado)", async function () {
    await edu.connect(school).createModule("Matemática", teacher.address);
    const data = edu.interface.encodeFunctionData("completeModule", [1]);
    const { metaTx, domain } = await buildMetaTx(edu, studentA.address, data);
    const signature = await studentA.signTypedData(
      domain,
      { MetaTransaction: META_TX_TYPE },
      metaTx
    );
    const { v, r, s } = ethers.Signature.from(signature);

    await expect(edu.executeMetaTransaction(metaTx, v, r, s)).to.be.revertedWith("nao matriculado");
  });

  it("registra auditoria com o ator original (signatário), não o relayer", async function () {
    await edu.connect(school).createModule("Leitura", teacher.address);
    const data = edu.interface.encodeFunctionData("createModule", ["História", teacher.address]);
    const { metaTx, domain } = await buildMetaTx(edu, school.address, data);
    const signature = await school.signTypedData(domain, { MetaTransaction: META_TX_TYPE }, metaTx);
    const { v, r, s } = ethers.Signature.from(signature);

    await edu.connect(studentA).executeMetaTransaction(metaTx, v, r, s);
    const count = await edu.getAuditCount();
    const last = await edu.getAudit(count);
    expect(last.actor).to.equal(school.address);
    expect(last.action).to.equal("MODULO_CRIADO");
  });
});

function keccakOf(s) {
  return ethers.keccak256(ethers.toUtf8Bytes(s));
}
