import { isOn } from './switches';

// Calls the fake payment service (external service step): examples/shared/payment-service.mjs

export type PaymentResult = { status: 'approved'; payment_id: string };

export async function charge(total: number, orderId: number): Promise<PaymentResult> {
  // H6: the environment variable with the payment service address is missing.
  const base = isOn('H6') ? undefined : process.env.PAYMENT_SERVICE_URL;
  if (!base) throw new Error('PAYMENT_SERVICE_URL is not set');

  // The switches tell the service how to behave (H3, H10, H11, Y3).
  const scenario = (['H3', 'H10', 'H11', 'Y3'] as const).find((a) => isOn(a)) ?? 'normal';
  const notifyUrl = `${process.env.KD_APP_URL ?? 'http://127.0.0.1:3000'}/api/payment/notification`;

  let response: Response;
  try {
    response = await fetch(`${base}/payment?scenario=${scenario}`, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ total, order: orderId, notify_url: notifyUrl }),
      // H3: the service waits 10 s; the client gives up after 3 s (timeout).
      signal: AbortSignal.timeout(3000),
    });
  } catch (e) {
    // AbortSignal.timeout throws a DOMException, which Next.js cannot report properly.
    // It becomes an ordinary Error; the original stays in `cause`.
    if (e instanceof Error && e.name === 'TimeoutError') {
      throw new Error('The payment service did not answer within 3 s (timeout)', { cause: e });
    }
    throw e;
  }
  if (!response.ok) throw new Error(`The payment service returned ${response.status}`);
  // H10: the service returns broken JSON; the parse error happens here.
  return (await response.json()) as PaymentResult;
}
