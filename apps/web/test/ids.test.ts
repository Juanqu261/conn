import { describe, expect, it } from "vitest";
import { githubLogin, uuidv7 } from "../src/api/ids";

describe("uuidv7", () => {
  it("matches the Conn uuidv7 pattern", () => {
    for (let i = 0; i < 50; i++) {
      expect(uuidv7()).toMatch(
        /^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/,
      );
    }
  });

  it("leads with the millisecond timestamp, so IDs sort by creation", () => {
    expect(uuidv7(0x0190_1234_5678).slice(0, 13)).toBe("01901234-5678");
    expect(uuidv7(1000) < uuidv7(2000)).toBe(true);
  });
});

describe("githubLogin", () => {
  it("accepts a login with or without @ and surrounding space", () => {
    expect(githubLogin("  @Bob-Builder ")).toBe("Bob-Builder");
    expect(githubLogin("alice")).toBe("alice");
  });

  it("refuses what cannot be a GitHub login", () => {
    for (const input of ["", "@", "-bob", "bob smith", "bob@example.com", "a".repeat(40)]) {
      expect(githubLogin(input)).toBeUndefined();
    }
  });
});
