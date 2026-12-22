<script lang="ts">
  import { stateName } from './i18n.svelte';

  let { state }: { state: string } = $props();
  const tone = $derived(
    ({
      Yeni: 'hata',
      Tekrarladı: 'hata',
      Gönderildi: 'gonderildi',
      'Düzeltme bekleniyor': 'gonderildi',
      Doğrulandı: 'dogrulandi',
      'Yok sayıldı': 'soluk',
    } as Record<string, string>)[state] ?? 'soluk',
  );
</script>

<span class="badge {tone}">{stateName(state)}</span>

<style>
  .badge {
    display: inline-flex;
    align-items: center;
    height: 24px;
    padding: 0 8px;
    border-radius: 6px;
    font-size: 12px;
    font-weight: 600;
    white-space: nowrap;
  }
  .hata {
    background: var(--hata-acik);
    color: var(--hata);
  }
  .gonderildi {
    background: var(--gonderildi);
    color: var(--gonderildi-yazi);
  }
  .dogrulandi {
    background: var(--dogrulandi-acik);
    color: var(--dogrulandi);
  }
  .soluk {
    background: var(--gomuk);
    color: var(--murekkep-2);
  }
</style>
