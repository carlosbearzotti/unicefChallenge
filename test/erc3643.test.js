import { expect } from "chai";
import { network } from "hardhat";

const { ethers, networkHelpers } = await network.create();

const TOPIC_ALUNO_ATIVO = 1;
const TOPIC_APROVADO_KYC = 2;

describe("ERC-3643 (T-REX)", function () {
  let claimTopics, trustedIssuers, identityRegistry;
  let onchainId, token;
  let owner, director, issuer, wallet, wallet2;

  async function deployIdentityStack() {
    const ClaimTopicsRegistry = await ethers.getContractFactory("ClaimTopicsRegistry");
    claimTopics = await ClaimTopicsRegistry.deploy();
    await claimTopics.waitForDeployment();
    await claimTopics.addClaimTopic(TOPIC_ALUNO_ATIVO);
    await claimTopics.addClaimTopic(TOPIC_APROVADO_KYC);

    const TrustedIssuersRegistry = await ethers.getContractFactory("TrustedIssuersRegistry");
    trustedIssuers = await TrustedIssuersRegistry.deploy();
    await trustedIssuers.waitForDeployment();
    await trustedIssuers.addTrustedIssuer(director.address, [
      TOPIC_ALUNO_ATIVO,
      TOPIC_APROVADO_KYC,
    ]);

    const IdentityRegistry = await ethers.getContractFactory("IdentityRegistry");
    identityRegistry = await IdentityRegistry.deploy();
    await identityRegistry.waitForDeployment();
    await identityRegistry.setClaimTopicsRegistry(await claimTopics.getAddress());
    await identityRegistry.setTrustedIssuersRegistry(await trustedIssuers.getAddress());
  }

  async function newOnchainId() {
    const ONCHAINID = await ethers.getContractFactory("ONCHAINID");
    const id = await ONCHAINID.deploy();
    await id.waitForDeployment();
    return id;
  }

  // Emite um claim ALUNO_ATIVO no ONCHAINID e registra a carteira no IdentityRegistry.
  // Aceita um signer ou um endereço (ex.: contrato TokenSender, que também precisa ser verificado).
  async function registerVerified(wallet, issuerAddress) {
    const id = await newOnchainId();
    await id.addClaim(TOPIC_ALUNO_ATIVO, 1, issuerAddress, "0x", "0x", "");
    const addr = typeof wallet === "string" ? wallet : wallet.address;
    await identityRegistry.registerIdentity(addr, await id.getAddress());
    return id;
  }

  beforeEach(async function () {
    [owner, director, issuer, wallet, wallet2] = await ethers.getSigners();

    await deployIdentityStack();

    const EduToken = await ethers.getContractFactory("EduToken");
    token = await EduToken.deploy();
    await token.waitForDeployment();
    await token.setIdentityRegistry(await identityRegistry.getAddress());
    await token.setMinter(owner.address);
  });

  describe("ONCHAINID (ERC-734/735)", function () {
    it("atribui a chave de gestão ao criador", async function () {
      const id = await newOnchainId();
      const managementKey = ethers.keccak256(ethers.solidityPacked(["address"], [owner.address]));
      expect(await id.keyHasPurpose(managementKey, 0)).to.equal(true);
    });

    it("só a chave de gestão altera chaves e claims", async function () {
      const id = await newOnchainId();
      const otherKey = ethers.keccak256(ethers.solidityPacked(["address"], [wallet.address]));
      await expect(id.connect(wallet).addKey(otherKey, 0, 1)).to.be.revertedWith(
        "ONCHAINID: nao autorizado"
      );
      await expect(
        id.connect(wallet).addClaim(1, 1, owner.address, "0x", "0x", "")
      ).to.be.revertedWith("ONCHAINID: nao autorizado");
    });

    it("emite e remove claims (ERC-735)", async function () {
      const id = await newOnchainId();
      const claimId = await id.addClaim.staticCall(
        TOPIC_ALUNO_ATIVO,
        1,
        director.address,
        "0x",
        "0x",
        ""
      );
      await id.addClaim(TOPIC_ALUNO_ATIVO, 1, director.address, "0x", "0x", "");
      const ids = await id.getClaimIdsByType(TOPIC_ALUNO_ATIVO);
      expect(ids).to.have.lengthOf(1);
      expect(ids[0]).to.equal(claimId);

      const c = await id.getClaim(ids[0]);
      expect(c.topic).to.equal(TOPIC_ALUNO_ATIVO);
      expect(c.issuer).to.equal(director.address);

      await id.removeClaim(ids[0]);
      expect(await id.getClaimIdsByType(TOPIC_ALUNO_ATIVO)).to.have.lengthOf(0);
    });
  });

  describe("IdentityRegistry", function () {
    it("restringe registros à Diretoria (owner)", async function () {
      await expect(
        identityRegistry.connect(wallet).registerIdentity(wallet.address, wallet.address)
      ).to.be.revertedWith("IdentityRegistry: somente a diretoria");
    });

    it("carteira registrada sem claim válido não é verificada", async function () {
      const id = await newOnchainId();
      await identityRegistry.registerIdentity(wallet.address, await id.getAddress());
      expect(await identityRegistry.contains(wallet.address)).to.equal(true);
      expect(await identityRegistry.isVerified(wallet.address)).to.equal(false);
    });

    it("carteira com claim de emissor confiável é verificada", async function () {
      await registerVerified(wallet, director.address);
      expect(await identityRegistry.isVerified(wallet.address)).to.equal(true);
      expect(
        await identityRegistry.isVerifiedFor(
          wallet.address,
          await identityRegistry.identity(wallet.address)
        )
      ).to.equal(true);
    });

    it("claim de emissor não confiável não verifica a carteira", async function () {
      const id = await newOnchainId();
      await id.addClaim(TOPIC_ALUNO_ATIVO, 1, wallet2.address, "0x", "0x", "");
      await identityRegistry.registerIdentity(wallet.address, await id.getAddress());
      expect(await identityRegistry.isVerified(wallet.address)).to.equal(false);
    });

    it("remove identidade", async function () {
      await registerVerified(wallet, director.address);
      await identityRegistry.removeIdentity(wallet.address);
      expect(await identityRegistry.contains(wallet.address)).to.equal(false);
      expect(await identityRegistry.isVerified(wallet.address)).to.equal(false);
    });

    it("registro em lote", async function () {
      const idA = await newOnchainId();
      const idB = await newOnchainId();
      await identityRegistry.registerIdentities(
        [wallet.address, wallet2.address],
        [await idA.getAddress(), await idB.getAddress()]
      );
      expect(await identityRegistry.contains(wallet.address)).to.equal(true);
      expect(await identityRegistry.contains(wallet2.address)).to.equal(true);
    });
  });

  describe("Compliance do EduToken", function () {
    it("canTransfer rejeita endereço não registrado", async function () {
      const [can, code] = await token.canTransfer(wallet.address);
      expect(can).to.equal(false);
      expect(code).to.equal("0x03"); // CL_IDENTITY_NOT_REGISTERED
    });

    it("canTransfer rejeita carteira sem claim válido", async function () {
      const id = await newOnchainId();
      await identityRegistry.registerIdentity(wallet.address, await id.getAddress());
      const [can, code] = await token.canTransfer(wallet.address);
      expect(can).to.equal(false);
      expect(code).to.equal("0x02"); // CL_NON_VERIFIED
    });

    it("canTransfer aceita carteira verificada", async function () {
      await registerVerified(wallet, director.address);
      const [can, code] = await token.canTransfer(wallet.address);
      expect(can).to.equal(true);
      expect(code).to.equal("0x01"); // CL_VERIFIED_AND_TRANSFERABLE
    });

    it("mint reverte para carteira sem identidade registrada", async function () {
      await expect(token.mint(wallet.address, 100)).to.be.revertedWith("identidade nao registrada");
    });

    it("mint reverte para carteira registrada sem claim válido", async function () {
      const id = await newOnchainId();
      await identityRegistry.registerIdentity(wallet.address, await id.getAddress());
      await expect(token.mint(wallet.address, 100)).to.be.revertedWith(
        "destinatario nao possui identidade verificada"
      );
    });

    it("mint funciona para carteira verificada", async function () {
      await registerVerified(wallet, director.address);
      await token.mint(wallet.address, 100);
      expect(await token.balanceOf(wallet.address)).to.equal(100);
    });

    it("transferência reverte se o destinatário não é verificado", async function () {
      await registerVerified(wallet, director.address);
      await token.mint(wallet.address, 100);
      const id = await newOnchainId();
      await identityRegistry.registerIdentity(wallet2.address, await id.getAddress());
      await expect(token.connect(wallet).transfer(wallet2.address, 50)).to.be.revertedWith(
        "destinatario nao possui identidade verificada"
      );
    });

    it("transferência funciona quando remetente e destinatário são verificados", async function () {
      await registerVerified(wallet, director.address);
      await registerVerified(wallet2, director.address);
      await token.mint(wallet.address, 100);
      await token.connect(wallet).transfer(wallet2.address, 40);
      expect(await token.balanceOf(wallet2.address)).to.equal(40);
    });

    it("pausa de emergência bloqueia operações", async function () {
      await registerVerified(wallet, director.address);
      await registerVerified(wallet2, director.address);
      await token.mint(wallet.address, 100);
      await token.pause();
      await expect(
        token.connect(wallet).transfer(wallet2.address, 1)
      ).to.be.revertedWithCustomError(token, "EnforcedPause");
      await token.unpause();
      await token.connect(wallet).transfer(wallet2.address, 1);
      expect(await token.balanceOf(wallet2.address)).to.equal(1);
    });
  });

  describe("TokenSender (time-lock, desativado por padrão)", function () {
    it("está desativado até a Diretoria ativá-lo", async function () {
      expect(await token.tokenSender()).to.equal(ethers.ZeroAddress);
    });

    it("transfere EDU com time-lock de 24h quando ativo", async function () {
      const TokenSender = await ethers.getContractFactory("TokenSender");
      const sender = await TokenSender.deploy(await token.getAddress());
      await sender.waitForDeployment();
      await token.setTokenSender(await sender.getAddress());

      await registerVerified(wallet, director.address);
      await registerVerified(wallet2, director.address);
      await registerVerified(await sender.getAddress(), director.address);
      await token.mint(wallet.address, 100);
      await token.connect(wallet).approve(await sender.getAddress(), 50);
      const expiry = (await ethers.provider.getBlock("latest")).timestamp + 7 * 24 * 60 * 60;
      await sender.transferWithTimeLock(wallet.address, wallet2.address, 50, expiry, "0x");
      const req = await sender.getTransferRequest(wallet.address, wallet2.address, 50);
      expect(req.isActive).to.equal(true);
      expect(await token.balanceOf(await sender.getAddress())).to.equal(50);

      // ainda não liberado
      await expect(sender.transfer(wallet.address, wallet2.address, 50)).to.be.revertedWith(
        "transferencia ainda em time-lock"
      );

      await networkHelpers.time.increase(24 * 60 * 60 + 1);

      await sender.transfer(wallet.address, wallet2.address, 50);
      expect(await token.balanceOf(wallet2.address)).to.equal(50);
      const after = await sender.getTransferRequest(wallet.address, wallet2.address, 50);
      expect(after.isActive).to.equal(false);
    });

    it("TokenSender reverte para carteira não verificada", async function () {
      const TokenSender = await ethers.getContractFactory("TokenSender");
      const sender = await TokenSender.deploy(await token.getAddress());
      await sender.waitForDeployment();
      await token.setTokenSender(await sender.getAddress());

      await registerVerified(wallet, director.address);
      await token.mint(wallet.address, 100);
      await token.connect(wallet).approve(await sender.getAddress(), 50);
      const expiry = (await ethers.provider.getBlock("latest")).timestamp + 7 * 24 * 60 * 60;

      // wallet2 não tem identidade: o timelock falha com mensagem de compliance
      await expect(
        sender.transferWithTimeLock(wallet.address, wallet2.address, 50, expiry, "0x")
      ).to.be.revertedWith("identidade nao registrada");
    });
  });
});
