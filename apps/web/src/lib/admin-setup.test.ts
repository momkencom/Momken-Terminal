import assert from "node:assert/strict";
import test from "node:test";
import {
  isValidAdminEmail,
  utf8ByteLength,
  validateAdminSetupInput,
} from "./admin-setup.ts";

test("accepts valid administrator setup input and normalizes name and email", () => {
  const result = validateAdminSetupInput(
    {
      full_name: "  Alex Rivera  ",
      email: "  Admin@Example.COM ",
      password: "a-strong-passphrase-123",
    },
    "a-strong-passphrase-123",
  );
  assert.equal(result.ok, true);
  if (result.ok) {
    assert.equal(result.data.full_name, "Alex Rivera");
    assert.equal(result.data.email, "admin@example.com");
    assert.equal(result.data.password, "a-strong-passphrase-123");
  }
});

test("rejects missing or overly long full name", () => {
  const missing = validateAdminSetupInput({
    full_name: "   ",
    email: "admin@example.com",
    password: "a-strong-passphrase-123",
  });
  assert.equal(missing.ok, false);
  if (!missing.ok) assert.equal(missing.field, "full_name");

  const tooLong = validateAdminSetupInput({
    full_name: "A".repeat(81),
    email: "admin@example.com",
    password: "a-strong-passphrase-123",
  });
  assert.equal(tooLong.ok, false);
  if (!tooLong.ok) assert.equal(tooLong.field, "full_name");
});

test("validates email syntax strictly", () => {
  assert.equal(isValidAdminEmail("admin@example.com"), true);
  assert.equal(isValidAdminEmail("not-an-email"), false);
  assert.equal(isValidAdminEmail("admin@localhost"), false);
  assert.equal(isValidAdminEmail("admin@example..com"), false);
  assert.equal(isValidAdminEmail("admin name@example.com"), false);
});

test("enforces UTF-8 byte length limits for passwords", () => {
  assert.equal(utf8ByteLength("abc"), 3);
  const tooShort = validateAdminSetupInput({
    full_name: "Alex",
    email: "admin@example.com",
    password: "short",
  });
  assert.equal(tooShort.ok, false);
  if (!tooShort.ok) assert.equal(tooShort.field, "password");

  const tooLong = validateAdminSetupInput({
    full_name: "Alex",
    email: "admin@example.com",
    password: "أ".repeat(37),
  });
  assert.equal(tooLong.ok, false);
  if (!tooLong.ok) assert.equal(tooLong.field, "password");
});

test("rejects mismatched password confirmation", () => {
  const result = validateAdminSetupInput(
    {
      full_name: "Alex",
      email: "admin@example.com",
      password: "a-strong-passphrase-123",
    },
    "different-passphrase-456",
  );
  assert.equal(result.ok, false);
  if (!result.ok) assert.equal(result.field, "confirm_password");
});
