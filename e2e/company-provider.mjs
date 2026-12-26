// Stands in for Microsoft in the tests: node e2e/company-provider.mjs <port>
// It lets anybody in with any address, so it is for development only.
import { createHash, generateKeyPairSync, randomUUID, sign } from "node:crypto";
import { createServer } from "node:http";

const port = Number(process.argv[2]);
const { publicKey, privateKey } = generateKeyPairSync("rsa", { modulusLength: 2048 });
/** A new key needs a new name: the API remembers keys by name. */
const kid = randomUUID();
/** What the browser brought, by the code that it got. */
const codes = new Map();
/** The ID of each account that has signed in. */
const people = new Map();

const encode = (value) => Buffer.from(JSON.stringify(value)).toString("base64url");
const escape = (text) => text.replace(/[^\w.~/:-]/g, (c) => `&#${c.codePointAt(0)};`);

function idToken({ directory, email, query }) {
  if (!people.has(email)) people.set(email, randomUUID());
  const now = Math.floor(Date.now() / 1000);
  const content = `${encode({ alg: "RS256", kid })}.${encode({
    iss: `http://localhost:${port}/${directory}/v2.0`,
    aud: query.get("client_id"),
    tid: directory,
    oid: people.get(email),
    preferred_username: email,
    nonce: query.get("nonce"),
    iat: now,
    exp: now + 3600,
  })}`;
  return `${content}.${sign("sha256", Buffer.from(content), privateKey).toString("base64url")}`;
}

createServer(async (request, response) => {
  const url = new URL(request.url, `http://localhost:${port}`);
  const json = (status, body) =>
    response.writeHead(status, { "Content-Type": "application/json" }).end(JSON.stringify(body));
  const [, directory] = url.pathname.split("/");
  if (url.pathname.endsWith("/discovery/v2.0/keys")) {
    return json(200, { keys: [{ ...publicKey.export({ format: "jwk" }), kid }] });
  }
  if (url.pathname.endsWith("/oauth2/v2.0/authorize")) {
    const email = url.searchParams.get("email");
    if (email) {
      const code = randomUUID();
      codes.set(code, { directory, email: email.toLowerCase(), query: url.searchParams });
      const back = new URL(url.searchParams.get("redirect_uri"));
      back.search = new URLSearchParams({ code, state: url.searchParams.get("state") });
      return response.writeHead(302, { Location: String(back) }).end();
    }
    const kept = [...url.searchParams]
      .map(
        ([name, value]) => `<input type="hidden" name="${escape(name)}" value="${escape(value)}">`,
      )
      .join("");
    return response
      .writeHead(200, { "Content-Type": "text/html" })
      .end(
        `<!doctype html><title>Company accounts</title><form>${kept}<label>Work account <input name="email"></label> <button>Next</button></form>`,
      );
  }
  if (url.pathname.endsWith("/oauth2/v2.0/token")) {
    let body = "";
    for await (const part of request) body += part;
    const form = new URLSearchParams(body);
    const known = codes.get(form.get("code"));
    codes.delete(form.get("code"));
    const proof = createHash("sha256").update(form.get("code_verifier")).digest("base64url");
    if (
      known?.query.get("code_challenge") !== proof ||
      known.query.get("redirect_uri") !== form.get("redirect_uri")
    ) {
      return json(400, { error: "invalid_grant" });
    }
    return json(200, { id_token: idToken(known) });
  }
  // The test looks at the console, where a missing icon counts as an error.
  response
    .writeHead(url.pathname === "/favicon.ico" ? 204 : url.pathname === "/" ? 200 : 404)
    .end();
}).listen(port, "127.0.0.1", () => console.log(`Company accounts on ${port}`));
