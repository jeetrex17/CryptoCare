> Historical/target-design document. The runnable Fabric implementation is documented in [HYPERLEDGER.md](HYPERLEDGER.md), [HTTP contract v0.6](demo/HTTP-CONTRACT-v0.6.md) and [SECURITY.md](SECURITY.md). Anonymous-referral/ZK/emergency or deployment claims below do not override the implemented contract.

# CryptoCare — System Design

> Target architecture / design notes. The current local executable is defined by [HTTP contract v0.5](demo/HTTP-CONTRACT-v0.5.md) and [threat validation](SECURITY.md). The current executable uses identified student-specific Authority requests and protects counselling content. Anonymous-referral claims below describe the historical/alternative design. Fabric, institutional authentication, and independent key custody are not implemented by the demo.

## 1. Goal

CryptoCare is a college counselling system with these privacy rules:

- A student reads only their own case.
- The assigned counsellor knows the student and reads the full case.
- The Dean reads only an anonymous referral identified by a random case ID.
- No infrastructure administrator can decrypt the identity-to-case mapping or
  counselling content stored by CryptoCare.
- No single administrator stores the complete student-ID-to-case-ID relationship.
- Important actions have a tamper-evident history in Hyperledger Fabric.

The design does not use zero-knowledge proofs. It uses normal college login,
random identifiers, separation between three administrators, end-to-end
encryption, hashes and Fabric endorsement policies.

## 2. People, identifiers and keys

Example student:

```text
Name:           Prashit Vora
Student ID:     202303049@dau.ac.in
Random user ID: user_7A
Random case ID: case_X91
```

`user_7A` identifies the account to CryptoCare. `case_X91` identifies the
counselling case. Neither value is calculated from the student ID.

Every application user has a public/private key pair:

| User | Public key (`pk`) | Private key (`sk`) |
|---|---|---|
| Student | Stored by CryptoCare | Kept on the student's device |
| Counsellor | Stored by CryptoCare | Kept on the counsellor's device |
| Dean | Stored by CryptoCare | Kept on the Dean's device |

A public key can lock data for its owner but cannot unlock it. Only the matching
private key can unlock it. Passwords are for login only and are never used as
encryption keys.

## 3. Three-admin separation

The college operates three Fabric organizations with separate credentials:

| Administrator | Stores or operates | Cannot directly see |
|---|---|---|
| IT/Auth admin | Student ID, salted password hash, random user ID and Auth peer | Case ID and case content |
| Counselling-system admin | Random user ID, case ID, ciphertext and Counselling peer | Real student identity or plaintext |
| Oversight admin | Fabric audit peer and ledger | Student identity or plaintext |

The relationship is split between two databases:

```text
Authentication database:
202303049@dau.ac.in -> user_7A

Case database:
user_7A -> case_X91
```

No single administrator has both databases. The complete identity mapping is
also stored in the case database, but only as ciphertext encrypted for the
student and assigned counsellor.

This protects against one administrator acting alone. Two administrators could
combine their mappings, so the separation of credentials and duties is a real
security requirement, not merely three accounts owned by the same person.

## 4. Architecture

```mermaid
flowchart LR
    S[Student device] --> A[College Auth Service]
    A -->|signed token: user_7A| S
    S --> C[CryptoCare Service]
    CO[Counsellor device] --> C
    D[Dean device] --> C

    A --> AD[(Auth DB<br/>student ID to user ID)]
    C --> CD[(Case DB<br/>user ID to case ID<br/>ciphertext only)]
    C --> F[Fabric network<br/>3 peers]
```

Encryption and decryption occur on user devices. CryptoCare transports and
stores encrypted bytes; it does not receive raw case keys or private keys.

## 5. Authentication and case creation

### Student login

1. Prashit logs into the college Auth Service with
   `202303049@dau.ac.in`, password and optionally MFA.
2. The Auth Service compares the password with an Argon2id salted password hash.
   It never stores the original password.
3. It returns a signed token containing `user_7A`, the `STUDENT` role, the
   student's public key and an expiry time. The token does not contain the
   student ID. Signing the public key prevents the case system from substituting
   a different key.
4. CryptoCare verifies the token with the Auth Service's public key without
   contacting the Auth Service.
5. CryptoCare resolves `user_7A -> case_X91` and returns only that case's
   encrypted data.

### First counselling meeting

1. The student and counsellor meet, so the counsellor already knows Prashit's
   real identity.
2. The student's device creates a key pair and shows the public key to the
   counsellor using a QR code or local transfer.
3. The counsellor verifies the signed student token and creates random
   `case_X91`.
4. The counsellor's device creates the encrypted identity mapping and first
   encrypted case version.
5. CryptoCare stores the random identifiers and ciphertext.

The counsellor can later recover Prashit's name, student ID and case ID from the
encrypted mapping. An infrastructure administrator cannot decrypt that mapping.

## 6. How case encryption works

Suppose the counselling note is:

```text
Prashit is experiencing academic stress.
```

The counsellor's device generates a random 256-bit case key, represented here as
`K-8294`, and encrypts the note with AES-256-GCM:

```text
encrypted_content = Encrypt(K-8294, counselling_note)
                  = X7F92A81...
```

The device then creates two encrypted copies of the same case key:

```text
key_for_student   = Encrypt(Prashit_public_key, K-8294)
                  = LOCKED-STUDENT-82...

key_for_counsellor = Encrypt(Counsellor_public_key, K-8294)
                   = LOCKED-COUNSELLOR-47...
```

The case database stores:

```text
case_X91
X7F92A81...              encrypted note
LOCKED-STUDENT-82...     case key locked for Prashit
LOCKED-COUNSELLOR-47...  case key locked for counsellor
```

It never stores `K-8294` or either private key.

When Prashit opens the case, his device performs:

```text
Decrypt(Prashit_private_key, LOCKED-STUDENT-82...) -> K-8294
Decrypt(K-8294, X7F92A81...)                       -> original note
```

The counsellor follows the same process with `Counsellor_private_key` and
`LOCKED-COUNSELLOR-47...`. The case administrator sees every stored value but
cannot recover `K-8294`.

Each encryption uses a fresh random nonce and an authentication tag. When the
assigned counsellor changes, a currently authorized user creates a new case key
and encrypts future versions for the new set of users.

## 7. Identity mapping and referral

### Encrypted identity mapping

The counsellor's device encrypts this object:

```text
{
  student_id: "202303049@dau.ac.in",
  name: "Prashit Vora",
  case_id: "case_X91"
}
```

It uses the same envelope-encryption pattern: one random mapping key encrypts
the object, and locked copies of that key are created for the student and
counsellor. Only those two users can read the complete relationship.

### Anonymous Dean referral

The counsellor creates a separate referral that excludes name, student ID,
email, phone number and other direct identifiers. A new referral key encrypts
it, and that key is locked for the Dean and counsellor:

```text
case_X91
encrypted_anonymous_referral
referral_key_for_dean
referral_key_for_counsellor
```

The Dean receives no case key and no identity-mapping key. Therefore, the Dean
can read the referral but not the full case or student identity.

## 8. Fabric's role

Fabric is the audit layer, not the location of counselling records. Each of the
three administrators controls one peer and one organization identity.

Fabric stores only:

- random case ID and event ID;
- action such as `CASE_CREATED`, `CASE_UPDATED` or `CASE_REFERRED`;
- pseudonymous actor/role, timestamp and version;
- SHA-256 hash of the stored ciphertext.

Fabric never stores student IDs, random user IDs, passwords, private keys, case
keys, identity mappings, counselling notes or referral text.

Important events require two of the three organizations to endorse them:

```text
OutOf(2, AuthMSP, CounsellingMSP, OversightMSP)
```

The chaincode supports creating and reading events but has no update or delete
operation. If ciphertext in the database is replaced, its hash no longer matches
Fabric. One administrator also cannot rewrite every peer's ledger copy or obtain
the endorsements required to create a false valid event.

## 9. Record correction, key loss and emergency access

- A correction creates version 2 and marks version 1 as superseded; it never
  deletes version 1 or its Fabric event.
- If the student loses their private key, the counsellor verifies them in person
  and locks the case key for the student's new public key.
- If the counsellor loses their key, the student can similarly authorize a new
  counsellor key. If both authorized users lose their keys, the record is
  unrecoverable unless the college deliberately adds an independently controlled
  recovery mechanism.
- Emergency identity disclosure is outside the basic MVP. If added, it must
  require an approved policy, two-person authorization and a Fabric audit event.

## 10. Security guarantees and limitations

Under this design:

- a copy of the case database does not reveal real identities or counselling
  text;
- the student and assigned counsellor can decrypt the full case;
- the Dean can decrypt only the anonymous referral;
- no single administrator directly holds the complete identity-to-case mapping;
- changing encrypted data is detected by authenticated encryption and Fabric;
- one Fabric administrator cannot silently rewrite the accepted audit history.

The design does not protect against all administrators colluding, a compromised
student/counsellor device, an authorized user copying plaintext, or identifying
details accidentally included in referral text. Login timing and IP-address
correlation are also outside the MVP. These limitations must be stated rather
than claiming absolute anonymity.

## 11. MVP build order

1. Implement the Auth Service, random user IDs, signed tokens and roles.
2. Implement the separate case database and random case IDs.
3. Add client-side user keys, case encryption and locked key copies.
4. Add encrypted identity mappings and counsellor assignment checks.
5. Add anonymous referrals encrypted for the Dean.
6. Deploy three Fabric organizations and record ciphertext hashes/events.
7. Test stolen databases, unauthorized users, modified records and one malicious
   administrator.
