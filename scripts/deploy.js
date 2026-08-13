import { network } from "hardhat";

const TOPIC_ALUNO_ATIVO = 1;
const TOPIC_APROVADO_KYC = 2;

async function main() {
  const { ethers } = await network.create();
  const [owner, school, teacher, , studentA, studentB] = await ethers.getSigners();

  // ---- Stack ERC-3643 (T-REX) ----
  const ClaimTopicsRegistry = await ethers.getContractFactory("ClaimTopicsRegistry");
  const claimTopics = await ClaimTopicsRegistry.deploy();
  await claimTopics.waitForDeployment();
  await claimTopics.addClaimTopic(TOPIC_ALUNO_ATIVO);
  await claimTopics.addClaimTopic(TOPIC_APROVADO_KYC);

  const TrustedIssuersRegistry = await ethers.getContractFactory("TrustedIssuersRegistry");
  const trustedIssuers = await TrustedIssuersRegistry.deploy();
  await trustedIssuers.waitForDeployment();
  await trustedIssuers.addTrustedIssuer(owner.address, [TOPIC_ALUNO_ATIVO, TOPIC_APROVADO_KYC]);

  const IdentityRegistry = await ethers.getContractFactory("IdentityRegistry");
  const identityRegistry = await IdentityRegistry.deploy();
  await identityRegistry.waitForDeployment();
  await identityRegistry.setClaimTopicsRegistry(await claimTopics.getAddress());
  await identityRegistry.setTrustedIssuersRegistry(await trustedIssuers.getAddress());

  const EduToken = await ethers.getContractFactory("EduToken");
  const token = await EduToken.deploy();
  await token.waitForDeployment();
  const tokenAddress = await token.getAddress();
  await token.setIdentityRegistry(await identityRegistry.getAddress());

  const EducaChain = await ethers.getContractFactory("EducaChain");
  const edu = await EducaChain.deploy(tokenAddress);
  await edu.waitForDeployment();
  const address = await edu.getAddress();

  await token.setMinter(address);
  await edu.setIdentityRegistry(await identityRegistry.getAddress());

  console.log("ClaimTopicsRegistry implantado em:", await claimTopics.getAddress());
  console.log("TrustedIssuersRegistry implantado em:", await trustedIssuers.getAddress());
  console.log("IdentityRegistry implantado em:", await identityRegistry.getAddress());
  console.log("EduToken implantado em:", tokenAddress);
  console.log("EducaChain implantado em:", address);
  console.log("Diretoria (owner/emissor confiável):", owner.address);

  // Cena demo: 1 escola, 1 professor, 3 alunos e 2 módulos
  // Responsável (guardião) = Diretoria (owner), um ator conhecido conforme anti-sybil.
  await edu.addSchool(school.address);
  await edu.connect(school).registerTeacher(teacher.address);
  await edu.registerStudent(studentA.address, owner.address);
  await edu.registerStudent(studentB.address, owner.address);

  // Identidades ERC-3643 dos alunos (ONCHAINID + claim da Diretoria + registro)
  for (const student of [studentA, studentB]) {
    const ONCHAINID = await ethers.getContractFactory("ONCHAINID");
    const id = await ONCHAINID.deploy();
    await id.waitForDeployment();
    await id.addClaim(TOPIC_ALUNO_ATIVO, 1, owner.address, "0x", "0x", "");
    await id.addClaim(TOPIC_APROVADO_KYC, 1, owner.address, "0x", "0x", "");
    await identityRegistry.registerIdentity(student.address, await id.getAddress());
  }

  await edu.connect(school).createModule("Matemática Básica", teacher.address);
  await edu.connect(school).createModule("Leitura e Alfabetização", teacher.address);

  console.log("Escola:", school.address);
  console.log("Professor:", teacher.address);
  console.log("Responsável (guardião):", owner.address);
  console.log("Alunos (identidade verificada):", studentA.address, studentB.address);
  console.log("Módulos criados: 2");

  console.log(
    "\nPronto. O frontend roda em MODO DEMO (simulação). Para interagir com o contrato, use a rede local (npx hardhat node)."
  );
}

main().catch((error) => {
  console.error(error);
  process.exitCode = 1;
});
