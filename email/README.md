# Email Templates Koda API

Direktori ini berisi seluruh template email berformat HTML untuk layanan Koda API.

## Struktur Direktori

Format penamaan dan penyimpanan:
`email/<kategori>/<nama_template>.html`

- `<kategori>`: Bagian fungsionalitas email (misalnya: `otp_register`, `otp_login`, `otp_reset_password`, `otp_change_email`).
- `<nama_template>`: Tujuan spesifik pengiriman email (misalnya: `kirim_otp_register.html`).

### Daftar Template Saat Ini:

1. **`email/otp_register/kirim_otp_register.html`**
   - **Tujuan**: Email pengiriman kode OTP untuk verifikasi pendaftaran akun baru.
2. **`email/otp_login/kirim_otp_login.html`**
   - **Tujuan**: Email pengiriman kode OTP saat autentikasi atau login akun belum terverifikasi.
3. **`email/otp_reset_password/kirim_otp_reset_password.html`**
   - **Tujuan**: Email pengiriman kode OTP untuk proses pemulihan dan pengaturan ulang kata sandi.
4. **`email/otp_change_email/kirim_otp_change_email.html`**
   - **Tujuan**: Email pengiriman kode OTP untuk konfirmasi pergantian alamat email akun.

---

## Variabel Template

Template menggunakan sintaks Go template (`html/template`):

| Variabel | Tipe | Deskripsi | Contoh |
|---|---|---|---|
| `{{.OTPCode}}` | string | Kode 6 digit OTP | `582910` |
| `{{.ValidMinutes}}` | int/string | Masa berlaku OTP (menit) | `10` |
| `{{.Year}}` | int/string | Tahun saat ini untuk copyright footer | `2026` |
| `{{.Email}}` | string | Alamat email tujuan penerima | `user@example.com` |
