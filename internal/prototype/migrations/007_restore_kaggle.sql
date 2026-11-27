-- Kaggle is explicitly included again by the product review of 27 November.
UPDATE sources SET data=(data-'disabled_reason')||jsonb_build_object('enabled',true,'adapter_available',true,'catalog_allowed',true,'status',CASE WHEN data->>'status'='disabled' THEN 'never' ELSE COALESCE(data->>'status','never') END) WHERE id='kaggle';
